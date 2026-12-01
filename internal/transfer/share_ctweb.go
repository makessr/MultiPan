package transfer

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// ctWebEndpointAccepted reports whether an account carries the CTFile web API
// address. Accounts saved without an explicit endpoint fall back to CtWebAPI,
// so an empty value is valid too.
func ctWebEndpointAccepted(a Account) bool {
	base := strings.TrimRight(strings.TrimSpace(a.Endpoint), "/")
	return base == "" || base == CtWebAPI
}

// ctfileSharePath matches the "/d/<owner>-<id>-<token>" path CTFile uses for
// share links. CTFile only publishes links under its own hosts.
var ctfileSharePath = regexp.MustCompile(`^/d/[A-Za-z0-9_-]{8,}$`)

// shareCtweb creates one individual link through the request the CTFile web
// drive uses. CTFile generates the passcode itself and offers no expiry or
// passcode setting, so the request carries only the target id and the result
// reports whatever the service returned. There is no list or recovery endpoint,
// which is why a failed or ambiguous call is reported as unknown instead of
// being replayed.
func shareCtweb(ctx context.Context, client *http.Client, a Account, op *shareOperation, checkOnly bool) ShareResult {
	unknown := func(message string) ShareResult {
		return ShareResult{State: "unknown", Message: message}
	}
	if checkOnly {
		return unknown("诚通分享没有可回读的接口，无法核对原操作；请到诚通网页版核对，不要重复创建 [SHARE-CTWEB/check]")
	}
	targets := shareTargets(op.in)
	if len(targets) != 1 {
		return unknown("诚通一次提交一个分享项目；请逐项创建 [SHARE-CTWEB/batch]")
	}
	var reply struct {
		Data struct {
			Passcode string `json:"passcode"`
			Links    []struct {
				ID       string `json:"id"`
				Name     string `json:"name"`
				Passcode string `json:"passcode"`
				URL      string `json:"url"`
			} `json:"share_links"`
		} `json:"data"`
	}
	c := newCtWebClient(client, a)
	if e := c.postAdaptive(ctx, "/home/file/share/create-individual-links", map[string]any{"ids": targets[0].ID}, &reply); e != nil {
		return unknown("诚通创建结果未确认，可能已创建；请到诚通网页版核对，不要重复创建 [SHARE-CTWEB/create] " + e.Error())
	}
	if len(reply.Data.Links) != 1 || strings.TrimSpace(reply.Data.Links[0].ID) != targets[0].ID {
		return unknown("诚通返回的分享项目与提交不一致，未展示链接；请到诚通网页版核对 [SHARE-CTWEB/target]")
	}
	link := strings.TrimSpace(reply.Data.Links[0].URL)
	normalized, e := shareURL("ctweb", link)
	if e != nil {
		return unknown("诚通返回的分享链接格式无法确认，请到诚通网页版核对 [SHARE-CTWEB/url]")
	}
	password := strings.TrimSpace(reply.Data.Links[0].Passcode)
	if password == "" {
		password = strings.TrimSpace(reply.Data.Passcode)
	}
	if password == "" {
		password = ctfileLinkPasscode(link)
	}
	message := "已创建诚通分享；提取码由诚通随机生成，诚通不支持设置有效期，链接和提取码以网页版显示为准。"
	if password == "" {
		message = "已创建诚通分享；诚通这次没有返回提取码，链接可能沿用已有分享设置或无需提取码。诚通不支持设置有效期，请到网页版核对。"
	}
	return ShareResult{
		State:    "ready",
		URL:      normalized,
		Password: password,
		Message:  message,
	}
}

// ctfileShareURL accepts the CTFile share link the web drive returns. CTFile
// appends the share passcode as ?p=, and the web client keeps it so the link
// opens without typing the code; other query fields and the fragment are
// dropped because they do not belong to the share.
func ctfileShareURL(raw string) (string, error) {
	u, err := safePublicDownloadURL(raw, nil)
	if err != nil || u.Port() != "" {
		return "", errors.New("诚通分享链接格式无效")
	}
	host := strings.ToLower(u.Hostname())
	if host != "ctfile.com" && !strings.HasSuffix(host, ".ctfile.com") || !ctfileSharePath.MatchString(u.Path) {
		return "", errors.New("诚通分享链接格式无效")
	}
	passcode := ctfileLinkPasscode(raw)
	u.RawQuery, u.Fragment, u.RawPath = "", "", ""
	if passcode != "" {
		u.RawQuery = url.Values{"p": []string{passcode}}.Encode()
	}
	return u.String(), nil
}

func ctfileLinkPasscode(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(u.Query().Get("p"))
}
