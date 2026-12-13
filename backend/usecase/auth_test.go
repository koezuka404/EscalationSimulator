package usecase

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"escalator/entity"
	"escalator/port"
	"escalator/rule"
	"escalator/scope"
)

func TestLogInSuccessClearsFailures(t *testing.T) {
	fx := newAuthFixture()
	fx.addUser(activeUser())
	fx.attempts.byKey[attemptKey("user@example.com", "203.0.113.5")] = entity.LoginAttempt{
		ID: "attempt-1", Email: "user@example.com", IPAddress: "203.0.113.5", FailedCount: 2,
	}
	result, err := fx.login.Execute(fx.ctx, "  User@Example.com ", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if result.AccessToken != "access-user-1-1" || result.RefreshToken != "raw-1" || result.CSRFToken != "raw-2" {
		t.Fatalf("印が違う: %+v", result)
	}
	if len(fx.sessions.saved) != 1 || fx.sessions.saved[0].TokenHash != "hash-raw-1" || fx.sessions.saved[0].UserID != "user-1" {
		t.Fatalf("再ログイン用の印の保存が違う: %+v", fx.sessions.saved)
	}
	if fx.users.byEmail["user@example.com"].FailedLoginCount != 0 {
		t.Fatal("成功したのに失敗回数が残っている")
	}
	cleared := fx.attempts.byKey[attemptKey("user@example.com", "203.0.113.5")]
	if cleared.FailedCount != 0 || !cleared.LockedUntil.IsZero() {
		t.Fatalf("接続元の失敗が残っている: %+v", cleared)
	}
	if len(fx.audit.entries) != 1 || fx.audit.entries[0].Action != entity.AuditLogin {
		t.Fatalf("ログインの記録が違う: %+v", fx.audit.entries)
	}
}

func TestLogInHidesMissingUser(t *testing.T) {
	fx := newAuthFixture()
	_, err := fx.login.Execute(fx.ctx, "missing@example.com", "secret")
	sameAuthError(t, err, rule.ErrLoginFailed)
	if fx.attempts.byKey[attemptKey("missing@example.com", "203.0.113.5")].FailedCount != 1 {
		t.Fatal("無いメールの失敗を数えていない")
	}
}

func TestLogInWrongPasswordThenLock(t *testing.T) {
	fx := newAuthFixture()
	fx.policy.MaxFailures = 2
	fx.login.policy.MaxFailures = 2
	fx.addUser(activeUser())
	_, err := fx.login.Execute(fx.ctx, "user@example.com", "wrong")
	sameAuthError(t, err, rule.ErrLoginFailed)
	if fx.users.byEmail["user@example.com"].FailedLoginCount != 1 {
		t.Fatal("パスワード違いを数えていない")
	}
	_, err = fx.login.Execute(fx.ctx, "user@example.com", "wrong")
	sameAuthError(t, err, rule.ErrLoginLocked)
	if !fx.users.byEmail["user@example.com"].LockedUntil.After(time.Now()) {
		t.Fatal("上限のあと、アカウントを止めていない")
	}
	if len(fx.audit.entries) != 1 || fx.audit.entries[0].Action != entity.AuditLoginLocked {
		t.Fatalf("停止の記録が違う: %+v", fx.audit.entries)
	}
}

func TestLogInRejectsLockedAccountBeforePassword(t *testing.T) {
	fx := newAuthFixture()
	user := activeUser()
	user.LockedUntil = time.Now().Add(time.Minute)
	fx.addUser(user)
	fx.passwords.called = false
	_, err := fx.login.Execute(fx.ctx, "user@example.com", "secret")
	sameAuthError(t, err, rule.ErrLoginLocked)
	if fx.passwords.called {
		t.Fatal("止まっているアカウントのパスワードを見ている")
	}
}

func TestLogInInactiveDoesNotCount(t *testing.T) {
	fx := newAuthFixture()
	user := activeUser()
	user.Status = entity.StatusSuspended
	fx.addUser(user)
	_, err := fx.login.Execute(fx.ctx, "user@example.com", "secret")
	sameAuthError(t, err, rule.ErrLoginFailed)
	if len(fx.users.loginStates) != 0 || len(fx.attempts.saved) != 0 {
		t.Fatal("利用できない状態なのに失敗回数を増やしている")
	}
}

func TestLogInStopsWhenAttemptAlreadyLocked(t *testing.T) {
	fx := newAuthFixture()
	fx.attempts.byKey[attemptKey("user@example.com", "203.0.113.5")] = entity.LoginAttempt{
		Email: "user@example.com", IPAddress: "203.0.113.5", LockedUntil: time.Now().Add(time.Minute),
	}
	_, err := fx.login.Execute(fx.ctx, "user@example.com", "secret")
	sameAuthError(t, err, rule.ErrLoginLocked)
	if fx.users.lookedUp {
		t.Fatal("接続元が止まっているのに利用者を探している")
	}
}

func TestLogOutRevokesHash(t *testing.T) {
	fx := newAuthFixture()
	logout := NewLogOut(fx.sessions, fx.secrets, NewAuditLog(fx.audit))
	if err := logout.Execute(fx.ctx, ""); err != nil {
		t.Fatal(err)
	}
	fx.sessions.userByHash["hash-old"] = "user-1"
	if err := logout.Execute(fx.ctx, "old"); err != nil {
		t.Fatal(err)
	}
	if len(fx.sessions.revoked) != 1 || fx.sessions.revoked[0] != "hash-old" {
		t.Fatalf("印を無効にしていない: %+v", fx.sessions.revoked)
	}
	if len(fx.audit.entries) != 1 || fx.audit.entries[0].Action != entity.AuditLogout {
		t.Fatalf("ログアウトの記録が違う: %+v", fx.audit.entries)
	}
	fx.sessions.findErr = port.ErrInvalidRefresh
	if err := logout.Execute(fx.ctx, "missing"); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshReusedClosesScreen(t *testing.T) {
	fx := newAuthFixture()
	fx.addUser(activeUser())
	screens := &closedScreens{}
	refresh := NewRefresh(fx.users, fx.sessions, fx.tokens, fx.secrets, fx.policy, screens, NewAuditLog(fx.audit))
	fx.sessions.rotateUser = "user-1"
	fx.sessions.reused = true
	_, err := refresh.Execute(fx.ctx, "old")
	sameAuthError(t, err, rule.ErrInvalidRefresh)
	if len(fx.users.bumped) != 1 || fx.users.bumped[0] != "user-1" {
		t.Fatalf("認証の版を上げていない: %+v", fx.users.bumped)
	}
	if len(screens.ids) != 1 || screens.ids[0] != "user-1" {
		t.Fatalf("画面を切っていない: %+v", screens.ids)
	}
	if fx.sessions.rotatedHash != "hash-old" {
		t.Fatalf("古い印のハッシュを渡していない: %s", fx.sessions.rotatedHash)
	}
}

func TestRefreshRejectsInactiveUser(t *testing.T) {
	fx := newAuthFixture()
	user := activeUser()
	user.Status = entity.StatusSuspended
	fx.addUser(user)
	refresh := NewRefresh(fx.users, fx.sessions, fx.tokens, fx.secrets, fx.policy, nil, NewAuditLog(fx.audit))
	fx.sessions.rotateUser = "user-1"
	_, err := refresh.Execute(fx.ctx, "old")
	sameAuthError(t, err, rule.ErrInvalidRefresh)
	_, err = refresh.Execute(fx.ctx, "")
	sameAuthError(t, err, rule.ErrInvalidRefresh)
}

func TestCurrentUserRejectsStaleVersion(t *testing.T) {
	fx := newAuthFixture()
	user := activeUser()
	user.AuthVersion = 2
	fx.addUser(user)
	current := NewCurrentUser(fx.users, fx.tokens)
	_, err := current.Execute(fx.ctx, "")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	_, err = current.Execute(fx.ctx, "bad")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	_, err = current.Execute(fx.ctx, "access-user-1-1")
	sameAuthError(t, err, rule.ErrUnauthenticated)
	user.AuthVersion = 1
	user.Status = entity.StatusActive
	fx.addUser(user)
	got, err := current.Execute(fx.ctx, "access-user-1-1")
	if err != nil || got.ID != "user-1" {
		t.Fatalf("今の利用者を取れていない: %+v %v", got, err)
	}
}

func TestSignUpStoresHashAndMapsTakenEmail(t *testing.T) {
	fx := newAuthFixture()
	signup := NewSignUp(fx.users, fx.passwords)
	_, err := signup.Execute(context.Background(), "申請者", "user@example.com", "short")
	sameAuthError(t, err, rule.ErrInvalidPassword)
	saved, err := signup.Execute(context.Background(), "申請者", " User@Example.com ", "abcde123")
	if err != nil {
		t.Fatal(err)
	}
	if saved.PasswordHash != "hash:abcde123" || saved.Email != "user@example.com" || saved.Role != entity.RoleApplicant || saved.CustomerID != "" {
		t.Fatalf("登録内容が違う: %+v", saved)
	}
	if strings.Contains(saved.PasswordHash, "abcde123") && saved.PasswordHash == "abcde123" {
		t.Fatal("パスワードそのものを保存している")
	}
	fx.users.saveErr = port.ErrEmailTaken
	_, err = signup.Execute(context.Background(), "申請者", "other@example.com", "abcde123")
	sameAuthError(t, err, rule.ErrEmailTaken)
}

type authFixture struct {
	ctx       context.Context
	users     *authUsers
	attempts  *memAttempts
	sessions  *memSessions
	passwords *plainPassword
	tokens    fixedTokens
	secrets   *seqSecrets
	audit     *memAudit
	policy    SessionPolicy
	login     *LogIn
}

func newAuthFixture() *authFixture {
	fx := &authFixture{
		ctx:       scope.WithClientIP(context.Background(), "203.0.113.5"),
		users:     &authUsers{byEmail: map[string]entity.User{}, byID: map[string]entity.User{}},
		attempts:  &memAttempts{byKey: map[string]entity.LoginAttempt{}},
		sessions:  &memSessions{userByHash: map[string]string{}},
		passwords: &plainPassword{},
		secrets:   &seqSecrets{},
		audit:     &memAudit{},
		policy:    SessionPolicy{RefreshTTL: time.Hour, MaxFailures: 5, Lock: time.Minute},
	}
	fx.login = NewLogIn(fx.users, fx.attempts, fx.sessions, fx.passwords, fx.tokens, fx.secrets, fx.policy, NewAuditLog(fx.audit))
	return fx
}

func (fx *authFixture) addUser(user entity.User) {
	fx.users.byEmail[user.Email] = user
	fx.users.byID[user.ID] = user
}

func activeUser() entity.User {
	return entity.User{
		ID:           "user-1",
		Email:        "user@example.com",
		PasswordHash: "hash:secret",
		Name:         "申請者",
		Role:         entity.RoleApplicant,
		Status:       entity.StatusActive,
		AuthVersion:  1,
	}
}

func attemptKey(email, ip string) string {
	return email + "|" + ip
}

func sameAuthError(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

type authUsers struct {
	byEmail         map[string]entity.User
	byID            map[string]entity.User
	loginStates     []entity.User
	bumped          []string
	saveErr         error
	lookedUp        bool
	names           map[string]string
	namesErr        error
	askedIDs        []string
	listed          []entity.User
	listErr         error
	applicants      []entity.User
	applicantsErr   error
	statusErr       error
	customerErr     error
	roleErr         error
	deleteErr       error
	findErr         error
	findCalls       int
	failAfter       int
	loginStateErr   error
	bumpErr         error
	updatedStatus   []entity.User
	updatedCustomer []entity.User
	updatedRole     []entity.User
	deleted         []entity.User
}

func (u *authUsers) Save(ctx context.Context, user entity.User) (entity.User, error) {
	if u.saveErr != nil {
		return entity.User{}, u.saveErr
	}
	if user.ID == "" {
		user.ID = "user-new"
	}
	u.byEmail[user.Email] = user
	u.byID[user.ID] = user
	return user, nil
}

func (u *authUsers) SaveAgent(ctx context.Context, user entity.User) (entity.User, error) {
	return u.Save(ctx, user)
}

func (u *authUsers) FindByID(ctx context.Context, id string) (entity.User, error) {
	u.findCalls++
	if u.failAfter > 0 && u.findCalls >= u.failAfter {
		if u.findErr != nil {
			return entity.User{}, u.findErr
		}
		return entity.User{}, errors.New("user")
	}
	if u.failAfter == 0 && u.findErr != nil {
		return entity.User{}, u.findErr
	}
	user, ok := u.byID[id]
	if !ok {
		return entity.User{}, port.ErrUserNotFound
	}
	return user, nil
}

func (u *authUsers) FindByEmail(ctx context.Context, email string) (entity.User, error) {
	u.lookedUp = true
	if u.findErr != nil {
		return entity.User{}, u.findErr
	}
	user, ok := u.byEmail[email]
	if !ok {
		return entity.User{}, port.ErrUserNotFound
	}
	return user, nil
}

func (u *authUsers) UpdateLoginState(ctx context.Context, user entity.User) error {
	if u.loginStateErr != nil {
		return u.loginStateErr
	}
	u.byEmail[user.Email] = user
	u.byID[user.ID] = user
	u.loginStates = append(u.loginStates, user)
	return nil
}

func (u *authUsers) UpdateCustomer(ctx context.Context, user entity.User) error {
	if u.customerErr != nil {
		return u.customerErr
	}
	u.byID[user.ID] = user
	u.updatedCustomer = append(u.updatedCustomer, user)
	return nil
}

func (u *authUsers) UpdateStatus(ctx context.Context, user entity.User) error {
	if u.statusErr != nil {
		return u.statusErr
	}
	u.byID[user.ID] = user
	u.updatedStatus = append(u.updatedStatus, user)
	return nil
}

func (u *authUsers) UpdateRole(ctx context.Context, user entity.User) error {
	if u.roleErr != nil {
		return u.roleErr
	}
	u.byID[user.ID] = user
	u.updatedRole = append(u.updatedRole, user)
	return nil
}

func (u *authUsers) MarkDeleted(ctx context.Context, user entity.User) error {
	if u.deleteErr != nil {
		return u.deleteErr
	}
	u.byID[user.ID] = user
	u.deleted = append(u.deleted, user)
	return nil
}

func (u *authUsers) BumpAuthVersion(ctx context.Context, id string) error {
	if u.bumpErr != nil {
		return u.bumpErr
	}
	u.bumped = append(u.bumped, id)
	return nil
}

func (u *authUsers) ListNames(ctx context.Context, ids []string) (map[string]string, error) {
	u.askedIDs = append([]string{}, ids...)
	if u.namesErr != nil {
		return nil, u.namesErr
	}
	if u.names != nil {
		return u.names, nil
	}
	return map[string]string{}, nil
}
func (u *authUsers) ListApplicants(ctx context.Context) ([]entity.User, error) {
	if u.applicantsErr != nil {
		return nil, u.applicantsErr
	}
	return u.applicants, nil
}
func (u *authUsers) List(ctx context.Context) ([]entity.User, error) {
	if u.listErr != nil {
		return nil, u.listErr
	}
	return u.listed, nil
}
func (u *authUsers) Count(ctx context.Context) (int, error) { return 0, nil }

type memAttempts struct {
	byKey     map[string]entity.LoginAttempt
	saved     []entity.LoginAttempt
	findErr   error
	saveErr   error
	findCalls int
	failAfter int
}

func (a *memAttempts) Find(ctx context.Context, email, ip string) (entity.LoginAttempt, error) {
	a.findCalls++
	if a.failAfter > 0 && a.findCalls >= a.failAfter {
		if a.findErr != nil {
			return entity.LoginAttempt{}, a.findErr
		}
		return entity.LoginAttempt{}, errors.New("attempt")
	}
	if a.failAfter == 0 && a.findErr != nil {
		return entity.LoginAttempt{}, a.findErr
	}
	return a.byKey[attemptKey(email, ip)], nil
}

func (a *memAttempts) Save(ctx context.Context, attempt entity.LoginAttempt) error {
	if a.saveErr != nil {
		return a.saveErr
	}
	a.byKey[attemptKey(attempt.Email, attempt.IPAddress)] = attempt
	a.saved = append(a.saved, attempt)
	return nil
}

type memSessions struct {
	saved       []entity.Session
	userByHash  map[string]string
	revoked     []string
	rotateUser  string
	reused      bool
	rotatedHash string
	findErr     error
	saveErr     error
	revokeErr   error
	rotateErr   error
}

func (s *memSessions) Save(ctx context.Context, session entity.Session) error {
	if s.saveErr != nil {
		return s.saveErr
	}
	s.saved = append(s.saved, session)
	return nil
}

func (s *memSessions) RevokeByHash(ctx context.Context, tokenHash string) error {
	if s.revokeErr != nil {
		return s.revokeErr
	}
	s.revoked = append(s.revoked, tokenHash)
	return nil
}

func (s *memSessions) FindUserIDByHash(ctx context.Context, tokenHash string) (string, error) {
	if s.findErr != nil {
		return "", s.findErr
	}
	return s.userByHash[tokenHash], nil
}

func (s *memSessions) Rotate(ctx context.Context, oldHash string, next entity.Session, now time.Time) (string, bool, error) {
	s.rotatedHash = oldHash
	if s.rotateErr != nil {
		return "", false, s.rotateErr
	}
	return s.rotateUser, s.reused, nil
}

type plainPassword struct {
	called  bool
	hashErr error
}

func (p *plainPassword) Hash(password string) (string, error) {
	if p.hashErr != nil {
		return "", p.hashErr
	}
	return "hash:" + password, nil
}

func (p *plainPassword) Matches(hash, password string) bool {
	p.called = true
	return hash == "hash:"+password
}

type fixedTokens struct {
	issueErr error
}

func (t fixedTokens) Issue(userID string, authVersion int, now time.Time) (string, time.Time, error) {
	if t.issueErr != nil {
		return "", time.Time{}, t.issueErr
	}
	return "access-" + userID + "-" + strconv.Itoa(authVersion), now.Add(time.Minute), nil
}

func (fixedTokens) Parse(raw string) (string, int, error) {
	parts := strings.Split(raw, "-")
	if len(parts) != 4 || parts[0] != "access" {
		return "", 0, errors.New("bad token")
	}
	version, err := strconv.Atoi(parts[3])
	if err != nil {
		return "", 0, err
	}
	return parts[1] + "-" + parts[2], version, nil
}

type seqSecrets struct {
	n      int
	failOn int
	fail   error
}

func (s *seqSecrets) New() (string, string, error) {
	s.n++
	if s.failOn > 0 && s.n == s.failOn {
		if s.fail != nil {
			return "", "", s.fail
		}
		return "", "", errors.New("secret")
	}
	raw := "raw-" + strconv.Itoa(s.n)
	return raw, "hash-" + raw, nil
}

func (s *seqSecrets) Hash(raw string) string {
	return "hash-" + raw
}

type memAudit struct {
	entries []entity.AuditEntry
	err     error
}

func (m *memAudit) Save(ctx context.Context, entry entity.AuditEntry) error {
	if m.err != nil {
		return m.err
	}
	m.entries = append(m.entries, entry)
	return nil
}

type closedScreens struct {
	ids []string
}

func (c *closedScreens) CloseUser(userID string) {
	c.ids = append(c.ids, userID)
}
