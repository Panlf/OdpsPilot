package securebox

import (
	"bytes"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEncryptRoundTrip(t *testing.T) {
	box, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("打开密钥库失败: %v", err)
	}
	enc, err := box.Encrypt("LTAI-test-key")
	if err != nil {
		t.Fatalf("加密失败: %v", err)
	}
	if enc == "LTAI-test-key" {
		t.Fatal("密文与明文相同")
	}
	plain, err := box.Decrypt(enc)
	if err != nil {
		t.Fatalf("解密失败: %v", err)
	}
	if plain != "LTAI-test-key" {
		t.Fatalf("解密结果不符: %q", plain)
	}
	// 空串按约定原样返回
	if enc, err := box.Encrypt(""); err != nil || enc != "" {
		t.Fatalf("空串加密应有特殊处理: %q %v", enc, err)
	}
}

// Windows 上密钥文件应是 DPAPI 封装格式，不再是可以直接复制的裸密钥。
func TestKeyFileIsProtected(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("非 Windows 平台不做 DPAPI 断言")
	}
	dir := t.TempDir()
	if _, err := Open(dir); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "key.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(raw, dpapiMagic) {
		t.Fatalf("密钥文件未被 DPAPI 封装，前 8 字节: %x", raw[:min(8, len(raw))])
	}
	if len(raw) == keySize {
		t.Fatal("密钥仍是裸 32 字节")
	}
}

// 旧版直接存 32 字节明文密钥的文件要能继续用，并且顺手升级成封装格式。
func TestLegacyKeyUpgradeKeepsData(t *testing.T) {
	dir := t.TempDir()
	key := make([]byte, keySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "key.bin")
	if err := os.WriteFile(path, key, 0o600); err != nil {
		t.Fatal(err)
	}

	first, err := Open(dir)
	if err != nil {
		t.Fatalf("旧版密钥读取失败: %v", err)
	}
	enc, err := first.Encrypt("LegacyAccessKey")
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS == "windows" {
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			t.Fatal(rerr)
		}
		if !bytes.HasPrefix(raw, dpapiMagic) {
			t.Fatal("旧密钥文件未升级为 DPAPI 封装")
		}
	}

	// 重新打开（走封装分支）后必须能解开同一份密文，说明密钥内容没变
	second, err := Open(dir)
	if err != nil {
		t.Fatalf("升级后重新打开失败: %v", err)
	}
	plain, err := second.Decrypt(enc)
	if err != nil {
		t.Fatalf("升级后解密失败: %v", err)
	}
	if plain != "LegacyAccessKey" {
		t.Fatalf("升级后解密结果不符: %q", plain)
	}
}

// 换了机器/账号导致密钥解不开时，应用必须还能启动：
// 备份旧密钥、另生成一把新的，已保存的 AccessKey 报「重新填写」而不是让程序起不来。
func TestUnreadableKeyRotates(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI 只在 Windows 上生效")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "key.bin")
	// 造一个格式正确但内容解不开的密钥文件（等价于从别的机器拷过来的）
	bogus := append(append([]byte{}, dpapiMagic...), bytes.Repeat([]byte{0xAB}, 64)...)
	if err := os.WriteFile(path, bogus, 0o600); err != nil {
		t.Fatal(err)
	}

	box, err := Open(dir)
	if err != nil {
		t.Fatalf("密钥解不开不应导致启动失败: %v", err)
	}
	enc, err := box.Encrypt("fresh-key-after-rotate")
	if err != nil {
		t.Fatalf("轮换后加密失败: %v", err)
	}
	if plain, err := box.Decrypt(enc); err != nil || plain != "fresh-key-after-rotate" {
		t.Fatalf("轮换后加解密异常: %q %v", plain, err)
	}
	// 旧密钥要留一份，方便回原机器排查
	matches, err := filepath.Glob(path + ".bak-*")
	if err != nil || len(matches) == 0 {
		t.Fatalf("旧密钥未备份: %v", err)
	}
}

// 旧密钥残留时解旧密文失败，错误信息要指向「重新填写」，而不是含糊的「坏了」。
func TestDecryptErrorMentionsReentry(t *testing.T) {
	box, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	enc, err := box.Encrypt("k1")
	if err != nil {
		t.Fatal(err)
	}
	other, err := Open(t.TempDir()) // 另一把密钥
	if err != nil {
		t.Fatal(err)
	}
	_, err = other.Decrypt(enc)
	if err == nil {
		t.Fatal("不同密钥不应解开密文")
	}
	if !strings.Contains(err.Error(), "重新填写") {
		t.Fatalf("错误信息缺少指引: %v", err)
	}
}
