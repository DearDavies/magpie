package redact

import (
	"strings"
	"testing"
)

// TestLarkDocIDGoesAsWritten is DeepStock's (#11458): Feishu's API calls a
// document's id a token, so the rule for ?token= took it, and the page's own
// link had a placeholder from then on, or with the format kept the id of
// another document. The id goes as written wherever the API has it.
func TestLarkDocIDGoesAsWritten(t *testing.T) {
	t.Cleanup(Forget)
	old := "doccn" + strings.Repeat("aB3", 6) + "x"
	texts := []string{
		"https://open.feishu.cn/open-apis/wiki/v2/spaces/node_by_token?token=" + docToken,
		"https://open.feishu.cn/open-apis/wiki/v2/spaces/get_node?token=" + docToken + "&obj_type=wiki",
		"curl 'https://open.larksuite.com/open-apis/wiki/v2/spaces/get_node?obj_type=docx&token=" + docToken + "'",
		"https://open.feishu.cn/open-apis/docx/v1/documents/" + docToken + "/raw_content",
		"https://open.feishu.cn/open-apis/drive/v1/files/" + docToken + "/comments?file_type=docx",
		"https://open.feishu.cn/open-apis/drive/v1/files?folder_token=" + docToken + "&page_size=50",
		"https://open.feishu.cn/open-apis/bitable/v1/apps/" + docToken + "/tables",
		"https://open.feishu.cn/open-apis/wiki/v2/spaces/get_node?token=" + old,
		`{"node": {"node_token":"` + docToken + `","obj_type":"docx"}}`,
		`{"obj_token": "` + docToken + `"}`,
		`{\"obj_token\": \"` + docToken + `\"}`,
		`{"app_token": "` + docToken + `", "table_id": "tblx"}`,
		`{"token": "` + docToken + `", "url": "https://acct.feishu.cn/docx/x"}`,
		"lark-cli drive +upload --folder-token " + docToken,
		// beside the page's own link
		"https://acct.feishu.cn/wiki/" + docToken + " 的节点 token: " + docToken,
	}
	link := "https://acct.feishu.cn/wiki/" + docToken
	for _, shape := range []bool{false, true} {
		for _, model := range []func([]string) [][]Found{nil, tokenModel} {
			o := Options{Secrets: true, Personal: true, Shape: shape, Model: model}
			for _, s := range texts {
				Forget()
				unmasked(t, o, s, link) // and the link after it
			}
			// known from elsewhere: a field of another service's
			Forget()
			Mask("api_key="+docToken, o)
			unmasked(t, o, texts...)
		}
	}
}

// TestLarkCredentialStillMasked is what Feishu's API has that does open
// something, and the same names on another service.
func TestLarkCredentialStillMasked(t *testing.T) {
	t.Cleanup(Forget)
	api := "https://open.feishu.cn/open-apis/"
	stillMasked(t, Options{Secrets: true, Personal: true, Model: tokenModel},
		[2]string{api + "wiki/v2/spaces/get_node?access_token=" + docToken, docToken},
		[2]string{api + "wiki/v2/spaces/get_node?token=x&user_access_token=" + docToken, docToken},
		[2]string{api + "bot/v2/hook/" + docToken, docToken},
		[2]string{api + "auth/v3/app_access_token/internal?token=" + docToken, docToken},
		[2]string{api + "wiki/v2/spaces/get_node?token=" + docToken + "Zz9", docToken}, // no document's id
		[2]string{"https://open.feishu.cn.example.com/open-apis/wiki/v2/spaces/get_node?token=" + docToken, docToken},
		[2]string{`feishu {"tenant_access_token": "` + docToken + `"}`, docToken},
		[2]string{`feishu {"app_secret": "` + docToken + `"}`, docToken},
		[2]string{"k3s node_token=" + docToken, docToken},
		[2]string{`{"app_token": "` + docToken + `"}`, docToken},
		[2]string{`{"token": "` + docToken + `"}`, docToken},
		// another service's, far from the text's Feishu link
		[2]string{"https://acct.feishu.cn/docx/x " + strings.Repeat("some words here ", 60) + "token: " + docToken, docToken},
	)
	// one parameter of a span is a document's id, the next a credential
	key := strings.Repeat("Kx7", 7)
	stillMasked(t, Options{Secrets: true, Personal: true},
		[2]string{api + "wiki/v2/spaces/get_node?token=" + docToken + "&access_token=" + key, key})
}
