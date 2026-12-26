package crypto

import "golang.org/x/crypto/bcrypt"

// パスワードを bcrypt でハッシュにする道具
type Bcrypt struct {
	//計算の重さ。大きいほど遅く、総当たりに強くなる
	cost int
}

func NewBcrypt(cost int) *Bcrypt {
	return &Bcrypt{cost: cost}
}

// パスワードをハッシュにする
// 保存するのはこの結果だけで、元のパスワードは残さない
func (b *Bcrypt) Hash(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), b.cost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// 入力したパスワードが、保存してあるハッシュと一致するかを返す
// 一致しなければ false。ハッシュから元のパスワードは戻さない
func (b *Bcrypt) Matches(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
