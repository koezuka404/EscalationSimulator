package httpx

import "strings"

// 画面が送ってきた Authorization の文字列から、ログイン用のトークンだけを取り出す
// 例: "Bearer access-user-1-1" を渡すと "access-user-1-1" が返る
// 取り出せないときは空文字を返す。呼び出し側はそれを「まだログインしていない」と判断する
func BearerToken(authorization string) string {
	//受け付ける形は「Bearer」のあとに空白が1つある文字列だけ
	//この空白まで含めて比べるので、"Bearer" だけではトークンありとみなさない
	const prefix = "Bearer "
	//先頭や末尾に空白が付いていても、比べる位置がずれないように先に削る
	value := strings.TrimSpace(authorization)
	//"Bearer " より短い文字列は、このあと先頭を切り出すと比較できない
	//そのため、短い場合はここで止めて空文字を返す
	//EqualFold は大文字と小文字を区別しない。"Bearer" と "bearer" を同じ方式として扱う
	if len(value) < len(prefix) || !strings.EqualFold(value[:len(prefix)], prefix) {
		//空、短すぎる、Basic など別の方式、のときはトークンを返さない
		return ""
	}
	//"Bearer " の後ろがトークン本体
	//"Bearer  access-user-1-1 " のように余分な空白があっても、削ってから返す
	//後ろが空白だけなら、削った結果は空文字になる
	return strings.TrimSpace(value[len(prefix):])
}
