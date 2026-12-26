package usecase

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"

	"escalator/entity"
	"escalator/output"
	"escalator/port"
	"escalator/rule"
	"escalator/scope"
)

// メールアドレスとパスワードでログインする操作
type LogIn struct {
	users    port.UserRepository
	attempts port.LoginAttemptRepository
	sessions port.SessionRepository
	password port.PasswordHasher
	tokens   port.TokenIssuer
	secrets  port.SecretTokens
	policy   SessionPolicy
	audit    *AuditLog
}

// ログインできたときに画面へ返す形。中身は output と同じ
type LoginResult = output.LoginResult

// ログインに必要な保存先、パスワードの照合、印の発行を渡して作る
func NewLogIn(users port.UserRepository, attempts port.LoginAttemptRepository, sessions port.SessionRepository, password port.PasswordHasher, tokens port.TokenIssuer, secrets port.SecretTokens, policy SessionPolicy, audit *AuditLog) *LogIn {
	return &LogIn{
		users:    users,
		attempts: attempts,
		sessions: sessions,
		password: password,
		tokens:   tokens,
		secrets:  secrets,
		policy:   policy,
		audit:    audit,
	}
}

// メールアドレスとパスワードを確かめ、ログインする
// 成功したときは、ログイン用トークン、再ログイン用の印、画面の利用者を返す
func (l *LogIn) Execute(ctx context.Context, email, password string) (LoginResult, error) {
	now := time.Now()
	//大文字と小文字の違いで、同じ人を別人として扱わないように揃える
	email = normalizeEmail(email)
	ip := scope.ClientIP(ctx)
	//このメールと接続元が、失敗の続きで止められているなら、パスワードを見る前に止める
	if err := l.rejectStoppedAttempt(ctx, email, ip, now); err != nil {
		return LoginResult{}, asRule(err)
	}
	user, err := l.users.FindByEmail(ctx, email)
	if errors.Is(err, port.ErrUserNotFound) {
		//いないメールでも失敗として数える
		//「そのメールは無い」とは返さず、パスワード違いと同じ失敗にする
		return LoginResult{}, l.recordUnknownFailure(ctx, email, ip, now)
	}
	if err != nil {
		return LoginResult{}, asRule(err)
	}
	//失敗が続いたあとの停止時間内なら、パスワードが合っていても入れない
	if rule.Locked(user, now) {
		return LoginResult{}, rule.ErrLoginLocked
	}
	if !l.password.Matches(user.PasswordHash, password) {
		return LoginResult{}, l.recordFailure(ctx, user, email, ip, now)
	}
	//停止中や削除済みの人は、パスワードが合っていても入れない
	//理由はパスワード違いと同じ文にして、状態を外から読めないようにする
	if user.Status != entity.StatusActive {
		return LoginResult{}, rule.ErrLoginFailed
	}
	//入れたので、この人の失敗回数と停止時刻を戻す
	user.FailedLoginCount = 0
	user.LockedUntil = time.Time{}
	if err := l.users.UpdateLoginState(ctx, user); err != nil {
		return LoginResult{}, asRule(err)
	}
	if err := l.clearAttempt(ctx, email, ip, now); err != nil {
		return LoginResult{}, asRule(err)
	}

	accessToken, expiresAt, err := l.tokens.Issue(user.ID, user.AuthVersion, now)
	if err != nil {
		return LoginResult{}, asRule(err)
	}
	//再ログイン用の印は、画面へ返す生の値と、保存するハッシュを一緒に作る
	refreshToken, refreshHash, err := l.secrets.New()
	if err != nil {
		return LoginResult{}, asRule(err)
	}
	csrfToken, _, err := l.secrets.New()
	if err != nil {
		return LoginResult{}, asRule(err)
	}
	//FamilyID は、このログインから続く再ログインのまとまりを区別する
	if err := l.sessions.Save(ctx, entity.Session{
		UserID:    user.ID,
		TokenHash: refreshHash,
		FamilyID:  uuid.NewString(),
		ExpiresAt: now.Add(l.policy.RefreshTTL),
	}); err != nil {
		return LoginResult{}, asRule(err)
	}
	l.audit.Record(ctx, user.ID, entity.AuditLogin, "user", user.ID, "ログインしました")
	return LoginResult{
		AccessToken:  accessToken,
		ExpiresAt:    expiresAt,
		RefreshToken: refreshToken,
		CSRFToken:    csrfToken,
		User:         user,
	}, nil
}

// 見つかった人のログイン失敗を数え、止められたら停止の失敗を返す
func (l *LogIn) recordFailure(ctx context.Context, user entity.User, email, ip string, now time.Time) error {
	user.FailedLoginCount++
	stopped := false
	//上限に達したら回数を戻し、一定時間ログインできないようにする
	if user.FailedLoginCount >= l.policy.MaxFailures {
		user.FailedLoginCount = 0
		user.LockedUntil = now.Add(l.policy.Lock)
		stopped = true
	}
	if err := l.users.UpdateLoginState(ctx, user); err != nil {
		return asRule(err)
	}
	if stopped {
		l.audit.Record(ctx, user.ID, entity.AuditLoginLocked, "user", user.ID, "ログインの失敗が続いたため、ログインを止めました")
	}
	//人ごとの失敗とは別に、メールと接続元の組み合わせでも失敗を数える
	attemptStopped, err := l.noteFailure(ctx, email, ip, now)
	if err != nil {
		return asRule(err)
	}
	if stopped || attemptStopped {
		return rule.ErrLoginLocked
	}
	return rule.ErrLoginFailed
}

// いないメールの失敗を、メールと接続元の組み合わせとして数える
func (l *LogIn) recordUnknownFailure(ctx context.Context, email, ip string, now time.Time) error {
	stopped, err := l.noteFailure(ctx, email, ip, now)
	if err != nil {
		return asRule(err)
	}
	if stopped {
		return rule.ErrLoginLocked
	}
	return rule.ErrLoginFailed
}

// このメールと接続元が、今ログインを止められているかを確かめる
func (l *LogIn) rejectStoppedAttempt(ctx context.Context, email, ip string, now time.Time) error {
	attempt, err := l.attempts.Find(ctx, email, ip)
	if err != nil {
		return asRule(err)
	}
	if rule.AttemptLocked(attempt, now) {
		return rule.ErrLoginLocked
	}
	return nil
}

// メールと接続元の失敗回数を1つ増やす
// 上限に達したら true を返し、一定時間ログインできないようにする
func (l *LogIn) noteFailure(ctx context.Context, email, ip string, now time.Time) (bool, error) {
	attempt, err := l.attempts.Find(ctx, email, ip)
	if err != nil {
		return false, asRule(err)
	}
	//初めての失敗でも、次から同じ組み合わせで探せるように値を入れる
	attempt.Email = email
	attempt.IPAddress = ip
	attempt.FailedCount++
	attempt.LastFailedAt = now
	attempt.UpdatedAt = now
	stopped := false
	if attempt.FailedCount >= l.policy.MaxFailures {
		attempt.FailedCount = 0
		attempt.LockedUntil = now.Add(l.policy.Lock)
		stopped = true
	}
	if err := l.attempts.Save(ctx, attempt); err != nil {
		return false, asRule(err)
	}
	return stopped, nil
}

// ログインできたメールと接続元の失敗回数を戻す
func (l *LogIn) clearAttempt(ctx context.Context, email, ip string, now time.Time) error {
	attempt, err := l.attempts.Find(ctx, email, ip)
	if err != nil {
		return asRule(err)
	}
	//失敗の記録がまだ無いときは、戻すものが無いので何もしない
	if attempt.ID == "" {
		return nil
	}
	attempt.FailedCount = 0
	attempt.LockedUntil = time.Time{}
	attempt.UpdatedAt = now
	return l.attempts.Save(ctx, attempt)
}

// メールアドレスの前後の空白を削り、小文字に揃える
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// 再ログイン用の印を無効にして、ログアウトする操作
type LogOut struct {
	secrets  port.SecretTokens
	sessions port.SessionRepository
	audit    *AuditLog
}

// ログアウトに必要な保存先と、印のハッシュ化を渡して作る
func NewLogOut(sessions port.SessionRepository, secrets port.SecretTokens, audit *AuditLog) *LogOut {
	return &LogOut{secrets: secrets, sessions: sessions, audit: audit}
}

// 再ログイン用の印を無効にする
// 印が空のときは、すでにログアウトしているものとして成功を返す
func (l *LogOut) Execute(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	hash := l.secrets.Hash(refreshToken)
	userID, err := l.sessions.FindUserIDByHash(ctx, hash)
	//無効な印でも、無効にする処理は続ける
	//それ以外の保存先の失敗だけ、ここで止める
	if err != nil && !errors.Is(err, port.ErrInvalidRefresh) {
		return asRule(err)
	}
	if err := l.sessions.RevokeByHash(ctx, hash); err != nil {
		return asRule(err)
	}
	//誰の印か分かったときだけ、ログアウトの記録を残す
	if userID != "" {
		l.audit.Record(ctx, userID, entity.AuditLogout, "user", userID, "ログアウトしました")
	}
	return nil
}

// その人の画面の常時接続を切る道具
type ScreenConnection interface {
	CloseUser(userID string)
}

// 再ログイン用の印を新しい印に替える操作
type Refresh struct {
	users    port.UserRepository
	sessions port.SessionRepository
	tokens   port.TokenIssuer
	secrets  port.SecretTokens
	policy   SessionPolicy
	screens  ScreenConnection
	audit    *AuditLog
}

// 再ログインに必要な保存先、印の発行、画面の接続を渡して作る
func NewRefresh(users port.UserRepository, sessions port.SessionRepository, tokens port.TokenIssuer, secrets port.SecretTokens, policy SessionPolicy, screens ScreenConnection, audit *AuditLog) *Refresh {
	return &Refresh{
		users:    users,
		sessions: sessions,
		tokens:   tokens,
		secrets:  secrets,
		policy:   policy,
		screens:  screens,
		audit:    audit,
	}
}

// 再ログイン用の印を新しい印に替え、使い回しを見つけたら画面の接続を切る
// 成功したときは、新しいログイン用トークンと新しい再ログイン用の印を返す
func (r *Refresh) Execute(ctx context.Context, refreshToken string) (LoginResult, error) {
	if refreshToken == "" {
		return LoginResult{}, rule.ErrInvalidRefresh
	}
	now := time.Now()
	//新しい印は、古い印を無効にする前に作っておく
	raw, hash, err := r.secrets.New()
	if err != nil {
		return LoginResult{}, asRule(err)
	}
	csrfToken, _, err := r.secrets.New()
	if err != nil {
		return LoginResult{}, asRule(err)
	}
	//古い印を無効にし、新しいハッシュを保存する
	//すでに使った印なら reused が true になる
	userID, reused, err := r.sessions.Rotate(ctx, r.secrets.Hash(refreshToken), entity.Session{
		TokenHash: hash,
		ExpiresAt: now.Add(r.policy.RefreshTTL),
	}, now)
	if err != nil {
		return LoginResult{}, asRule(err)
	}
	if reused {
		//使い回しは盗まれた可能性があるので、今持っているログイン用トークンも使えなくする
		if err := r.users.BumpAuthVersion(ctx, userID); err != nil {
			return LoginResult{}, asRule(err)
		}
		r.audit.Record(ctx, userID, entity.AuditRefreshReused, "user", userID, "無効な印の再利用を見つけました")
		if r.screens != nil {
			r.screens.CloseUser(userID)
			log.Printf("使い回された印を見つけたため、その人の画面の接続を切りました。user_id=%s", userID)
			r.audit.Record(ctx, userID, entity.AuditConnectionClosed, "user", userID, "画面の接続を切りました")
		}
		return LoginResult{}, rule.ErrInvalidRefresh
	}
	user, err := r.users.FindByID(ctx, userID)
	//人がいない、または利用中でなければ、印が正しくても入れない
	if err != nil || user.Status != entity.StatusActive {
		return LoginResult{}, rule.ErrInvalidRefresh
	}
	accessToken, expiresAt, err := r.tokens.Issue(user.ID, user.AuthVersion, now)
	if err != nil {
		return LoginResult{}, asRule(err)
	}
	return LoginResult{
		AccessToken:  accessToken,
		ExpiresAt:    expiresAt,
		RefreshToken: raw,
		CSRFToken:    csrfToken,
		User:         user,
	}, nil
}

// ログイン用トークンから、今の利用者を取る操作
type CurrentUser struct {
	users  port.UserRepository
	tokens port.TokenVerifier
}

// 利用者の読み出しと、トークンの確認を渡して作る
func NewCurrentUser(users port.UserRepository, tokens port.TokenVerifier) *CurrentUser {
	return &CurrentUser{users: users, tokens: tokens}
}

// ログイン用トークンから、今の利用者を取る
// 空、壊れている、人がいない、利用中でない、版が古い、のどれでも未ログインとして返す
func (c *CurrentUser) Execute(ctx context.Context, token string) (entity.User, error) {
	if token == "" {
		return entity.User{}, rule.ErrUnauthenticated
	}
	userID, authVersion, err := c.tokens.Parse(token)
	if err != nil || userID == "" {
		return entity.User{}, rule.ErrUnauthenticated
	}
	user, err := c.users.FindByID(ctx, userID)
	//版が違うときは、停止や役割変更のあとに古いトークンが残っている
	if err != nil || user.Status != entity.StatusActive || user.AuthVersion != authVersion {
		return entity.User{}, rule.ErrUnauthenticated
	}
	return user, nil
}

// 申請者を登録する操作
type SignUp struct {
	users    port.UserRepository
	password port.PasswordHasher
}

// 登録に必要な保存先と、パスワードのハッシュ化を渡して作る
func NewSignUp(users port.UserRepository, password port.PasswordHasher) *SignUp {
	return &SignUp{users: users, password: password}
}

// 申請者を登録する
// 成功したときは、保存した利用者を返す
func (s *SignUp) Execute(ctx context.Context, name, email, password string) (entity.User, error) {
	//名前、メール、パスワードの決まりを先に確かめる
	user, err := rule.NewApplicant(name, email, password)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	//保存するのは生のパスワードではなく、ハッシュだけ
	hash, err := s.password.Hash(password)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	user.PasswordHash = hash
	saved, err := s.users.Save(ctx, user)
	if err != nil {
		return entity.User{}, asRule(err)
	}
	return saved, nil
}

// ログインを止める回数と、再ログインできる時間
type SessionPolicy struct {
	RefreshTTL  time.Duration
	MaxFailures int
	Lock        time.Duration
}
