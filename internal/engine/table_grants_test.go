package engine

import (
	"encoding/json"
	"testing"

	"OdpsPilot/internal/model"
)

// taskResult 拼出 show grants 的 task result 外壳：{"errorCode":0,"result":"<inner>"}
func taskResult(t *testing.T, inner string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"errorCode": 0, "result": inner})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

func TestParseGrantResultACLAndPolicy(t *testing.T) {
	inner := `{"12":{"rec":{
		"1":{"map":["str","lst",1,{"user/RAM$1:someone":["str",1,"Describe"]}]},
		"2":{"map":["str","lst",2,{
			"user/RAM$123456:sjj_sxmgsjjc_sjc":["str",1,"Select"],
			"role/role_dev":["rec",1,{"1":{"str":"Allow"},"3":{"lst":["str",1,"odps:Read","odps:Write"]}}]
		}]},
		"3":{"map":["str","lst",1,{"role/role_project_admin":["rec",1,{"1":{"str":"Allow"},"3":{"lst":["str",1,"odps:*"]}}]}]}
	}}}`

	out := &model.TableGrants{Grants: []model.TableGrant{}}
	parseGrantResult(taskResult(t, inner), out)

	if out.Error != "" {
		t.Fatalf("unexpected error: %s", out.Error)
	}
	if len(out.Grants) != 4 {
		t.Fatalf("want 4 grants, got %d: %+v", len(out.Grants), out.Grants)
	}

	byPrincipal := map[string]model.TableGrant{}
	for _, g := range out.Grants {
		byPrincipal[g.Principal] = g
	}

	acl, ok := byPrincipal["user/RAM$123456:sjj_sxmgsjjc_sjc"]
	if !ok {
		t.Fatalf("ACL 条目缺失: %+v", out.Grants)
	}
	if acl.Kind != "USER" || acl.Name != "sjj_sxmgsjjc_sjc" || acl.Source != "ACL" {
		t.Fatalf("ACL 解析错误: %+v", acl)
	}
	if len(acl.Privileges) != 1 || acl.Privileges[0] != "Select" {
		t.Fatalf("ACL 权限解析错误: %+v", acl.Privileges)
	}

	role, ok := byPrincipal["role/role_dev"]
	if !ok {
		t.Fatalf("Policy 条目缺失: %+v", out.Grants)
	}
	// role_dev 出现在 ACL 分节里，来源就该按分节算成 ACL
	if role.Kind != "ROLE" || role.Source != "ACL" {
		t.Fatalf("Policy 解析错误: %+v", role)
	}
	if len(role.Privileges) != 2 || role.Privileges[0] != "odps:Read" || role.Privileges[1] != "odps:Write" {
		t.Fatalf("Policy 权限解析错误: %+v", role.Privileges)
	}

	// 分节 3 才是 Policy 来源
	admin, ok := byPrincipal["role/role_project_admin"]
	if !ok {
		t.Fatalf("分节 3 条目缺失: %+v", out.Grants)
	}
	if admin.Source != "POLICY" || admin.Privileges[0] != "odps:*" {
		t.Fatalf("POLICY 来源解析错误: %+v", admin)
	}
}

func TestParseGrantResultDenyKeepsEffect(t *testing.T) {
	inner := `{"12":{"rec":{"2":{"map":["str","lst",1,{
		"user/RAM$9:proj_x":["rec",1,{"1":{"str":"Deny"},"3":{"lst":["str",1,"odps:Select"]}}]
	}]}}}}`

	out := &model.TableGrants{Grants: []model.TableGrant{}}
	parseGrantResult(taskResult(t, inner), out)

	if len(out.Grants) != 1 {
		t.Fatalf("want 1 grant, got %d", len(out.Grants))
	}
	if got := out.Grants[0].Privileges[0]; got != "Deny:odps:Select" {
		t.Fatalf("Deny 效果丢失: %q", got)
	}
}

func TestParseGrantResultFallbackStructure(t *testing.T) {
	// 不按 12.rec 组织，走宽松遍历也要能收出来
	inner := `{"SomethingElse":{"user/RAM$7:proj_y":["str",1,"Alter"]}}`

	out := &model.TableGrants{Grants: []model.TableGrant{}}
	parseGrantResult(taskResult(t, inner), out)

	if len(out.Grants) != 1 {
		t.Fatalf("fallback 未生效, got %d", len(out.Grants))
	}
	if out.Grants[0].Name != "proj_y" || out.Grants[0].Privileges[0] != "Alter" {
		t.Fatalf("fallback 解析错误: %+v", out.Grants[0])
	}
}

func TestParseGrantResultEmptyACL(t *testing.T) {
	inner := `{"12":{"rec":{"2":{"map":["str","lst",0,{}]}}}}`

	out := &model.TableGrants{Grants: []model.TableGrant{}}
	parseGrantResult(taskResult(t, inner), out)

	if len(out.Grants) != 0 {
		t.Fatalf("无授权时不该产生条目: %+v", out.Grants)
	}
	if out.Error != "" {
		t.Fatalf("无授权不算错误: %s", out.Error)
	}
}

func TestParseGrantResultErrorCode(t *testing.T) {
	raw := `{"errorCode":1,"result":"Authorization Failed: no permission to read table"}`
	out := &model.TableGrants{Grants: []model.TableGrant{}}
	parseGrantResult(raw, out)

	if out.Error == "" {
		t.Fatal("errorCode 非 0 时应带出错误信息")
	}
	if len(out.Grants) != 0 {
		t.Fatalf("出错时不该有授权条目: %+v", out.Grants)
	}
}
