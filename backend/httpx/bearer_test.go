package httpx

import "testing"

func TestBearerTokenTakesTheToken(t *testing.T) {
	cases := []struct {
		name          string
		authorization string
		want          string
	}{
		{name: "Bearer のトークン", authorization: "Bearer access-user-1-1", want: "access-user-1-1"},
		{name: "大文字小文字は見ない", authorization: "bearer access-user-1-1", want: "access-user-1-1"},
		{name: "前後の空白を削る", authorization: "  Bearer access-user-1-1  ", want: "access-user-1-1"},
		{name: "トークンの空白を削る", authorization: "Bearer  access-user-1-1 ", want: "access-user-1-1"},
		{name: "空", authorization: "", want: ""},
		{name: "短い", authorization: "Bearer", want: ""},
		{name: "方式が違う", authorization: "Basic access-user-1-1", want: ""},
		{name: "トークンが無い", authorization: "Bearer ", want: ""},
	}
	for _, tc := range cases {
		got := BearerToken(tc.authorization)
		if got != tc.want {
			t.Fatalf("%s: %q", tc.name, got)
		}
	}
}
