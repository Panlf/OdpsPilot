// Package securebox 对本地保存的 AccessKey 做静态加密。
//
// 两层防护：
//  1. key.bin 中的密钥在 Windows 上额外用 DPAPI（CryptProtectData）按当前用户封装，
//     这样只把配置目录拷到别的电脑/别的账号下，密钥解不开，密文也就解不开；
//     旧版直接存明文字节的文件会在首次读取时自动升级。
//  2. AccessKey 用 AES-256-GCM 加密后存进 config.json，避免明文随配置被随手拷走。
//
// 这不是硬件级安全方案：能读到当前用户会话的攻击者仍然可以调用 DPAPI 解开，
// 目的是让「拷走整个目录」这条最常见的泄漏路径失效。
package securebox

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"
)

const keySize = 32

// dpapiMagic 标记 key.bin 里的内容是被 DPAPI 封装过的密钥。
// 保留旧版（裸 32 字节）的读取分支，用户升级后不会丢已保存的 AccessKey。
var dpapiMagic = []byte("ODPSPILOT-DPAPI-1\n")

// Box 持有本机密钥。
type Box struct {
	aead cipher.AEAD
}

// Open 加载或创建密钥文件。
func Open(dir string) (*Box, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("创建配置目录失败: %w", err)
	}
	path := filepath.Join(dir, "key.bin")
	raw, err := os.ReadFile(path)
	var key []byte
	switch {
	case err == nil:
		key, err = loadKey(path, raw)
		if err != nil {
			return nil, err
		}
	case errors.Is(err, os.ErrNotExist):
		key = make([]byte, keySize)
		if _, err := io.ReadFull(rand.Reader, key); err != nil {
			return nil, fmt.Errorf("生成密钥失败: %w", err)
		}
		if err := writeKey(path, key); err != nil {
			return nil, fmt.Errorf("写入密钥失败: %w", err)
		}
	default:
		return nil, fmt.Errorf("读取密钥失败: %w", err)
	}
	if len(key) != keySize {
		return nil, fmt.Errorf("密钥文件长度异常: %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// loadKey 解析密钥文件内容，顺带把旧版的裸密钥升级成 DPAPI 封装。
func loadKey(path string, raw []byte) ([]byte, error) {
	if bytes.HasPrefix(raw, dpapiMagic) {
		key, err := unprotectKey(raw[len(dpapiMagic):])
		if err == nil {
			return key, nil
		}
		// 解不开通常是换了电脑或换了 Windows 账号：DPAPI 按用户封装，跨机器就没有权限了。
		// 这里不能直接报错，否则整个应用都起不来。做法是留一份 .bak 备查、另生成新密钥，
		// 应用照常启动，只是已保存的 AccessKey 解不开，用户重新填一次即可。
		backup := path + ".bak-" + time.Now().Format("20060102-150405")
		if rerr := os.Rename(path, backup); rerr == nil {
			log.Printf("[securebox] 本机密钥无法解开（可能换过机器或账号），已备份到 %s 并重新生成", backup)
		} else {
			log.Printf("[securebox] 本机密钥无法解开，且备份失败: %v", rerr)
		}
		newKey := make([]byte, keySize)
		if _, rerr := io.ReadFull(rand.Reader, newKey); rerr != nil {
			return nil, fmt.Errorf("生成新密钥失败: %w", rerr)
		}
		if werr := writeKey(path, newKey); werr != nil {
			return nil, fmt.Errorf("写入新密钥失败: %w", werr)
		}
		return newKey, nil
	}
	// 旧版明文密钥：先按原来的方式用起来，再尽力升级文件格式
	if len(raw) != keySize {
		return nil, fmt.Errorf("密钥文件长度异常: %d", len(raw))
	}
	if err := writeKey(path, raw); err != nil {
		log.Printf("[securebox] 升级密钥文件格式失败（不影响本次使用）: %v", err)
	}
	return raw, nil
}

// writeKey 写密钥文件；平台支持时用 DPAPI 封装后再落盘。
func writeKey(path string, key []byte) error {
	data := key
	if wrapped, ok := protectKey(key); ok {
		data = append(append([]byte{}, dpapiMagic...), wrapped...)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Encrypt 返回 base64(nonce|ciphertext)，空串原样返回。
func (b *Box) Encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := b.aead.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt 还原密文；空串返回空串。
func (b *Box) Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("密钥数据损坏: %w", err)
	}
	ns := b.aead.NonceSize()
	if len(raw) < ns {
		return "", errors.New("密钥数据损坏: 长度不足")
	}
	plain, err := b.aead.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		// 密钥轮换过（换机器/账号）时旧密文必然解不开，提示要能指向「重填」而不是「坏了」
		return "", fmt.Errorf("AccessKey 解密失败，密钥可能已变更，请在连接管理中重新填写: %w", err)
	}
	return string(plain), nil
}
