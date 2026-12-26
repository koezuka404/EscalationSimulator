package controller

import (
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"

	"escalator/entity"
	"escalator/output"
	"escalator/rule"
)

// チケットの一覧、詳細、起票、完了、緊急度の変更、待ちへの戻し、対応メモを受け持つ
type TicketAPI struct {
	create   createTicketUsecase
	close    closeTicketUsecase
	severity changeSeverityUsecase
	release  returnTicketUsecase
	mine     listMyTicketsUsecase
	show     showTicketUsecase
	note     addWorkNoteUsecase
}

func NewTicketAPI(create createTicketUsecase, close closeTicketUsecase, severity changeSeverityUsecase, release returnTicketUsecase, mine listMyTicketsUsecase, show showTicketUsecase, note addWorkNoteUsecase) *TicketAPI {
	return &TicketAPI{create: create, close: close, severity: severity, release: release, mine: mine, show: show, note: note}
}

// 申請者の自分のチケット一覧を返す
// 成功したときは 200 と、自分のチケットを並べた配列を返す
func (a *TicketAPI) ListMine(c echo.Context) error {
	tickets, err := a.mine.Execute(c.Request().Context(), accessToken(c))
	if err != nil {
		return writeMyTicketsError(c, err)
	}
	//件数が 0 でも null ではなく空の配列を返す
	body := make([]myTicketJSON, 0, len(tickets))
	for _, ticket := range tickets {
		body = append(body, toMyTicketJSON(ticket))
	}
	return c.JSON(http.StatusOK, body)
}

// チケットの詳細を返す
// URL の id が対象のチケット。成功したときは 200 と、詳細の JSON を返す
func (a *TicketAPI) Show(c echo.Context) error {
	detail, err := a.show.Execute(c.Request().Context(), accessToken(c), c.Param("id"))
	if err != nil {
		return writeShowTicketError(c, err)
	}
	return c.JSON(http.StatusOK, toTicketDetailJSON(detail))
}

// 対応メモの追加を受ける
// URL の id が対象のチケット。新しく残せたときは 201 と、保存したメモを返す
func (a *TicketAPI) AddNote(c echo.Context) error {
	var body workNoteRequestJSON
	if err := c.Bind(&body); err != nil {
		return c.JSON(http.StatusBadRequest, messageJSON{Message: "送られた内容を読み取れませんでした。対応メモを入力してください"})
	}
	note, err := a.note.Execute(c.Request().Context(), accessToken(c), c.Param("id"), body.Body)
	if err != nil {
		return writeWorkNoteError(c, err)
	}
	//保存したメモを、画面が読む項目名のまま返す
	return c.JSON(http.StatusCreated, savedWorkNoteJSON{
		ID:         note.ID,
		TicketID:   note.TicketID,
		Body:       note.Body,
		AuthorName: note.AuthorName,
		CreatedAt:  note.CreatedAt,
	})
}

// チケットの起票を受ける
// 新しく作れたときは 201 と、作ったチケットを返す
func (a *TicketAPI) Create(c echo.Context) error {
	var body createTicketJSON
	if err := c.Bind(&body); err != nil {
		return c.JSON(http.StatusBadRequest, messageJSON{Message: "送られた内容を読み取れませんでした。件名、詳細、種類、緊急度を入力してください"})
	}
	ticket, err := a.create.Execute(
		c.Request().Context(),
		accessToken(c),
		body.Title,
		body.Description,
		body.Category,
		body.Severity,
	)
	if err != nil {
		return writeCreateTicketError(c, err)
	}
	return c.JSON(http.StatusCreated, toTicketJSON(ticket))
}

// チケットの完了を受ける
// URL の id が対象のチケット。成功したときは 200 と、完了したチケットを返す
func (a *TicketAPI) Close(c echo.Context) error {
	var body closeTicketJSON
	if err := c.Bind(&body); err != nil {
		return c.JSON(http.StatusBadRequest, messageJSON{Message: "送られた内容を読み取れませんでした。終了コメントを入力してください"})
	}
	ticket, err := a.close.Execute(c.Request().Context(), accessToken(c), c.Param("id"), body.Comment)
	if err != nil {
		return writeCloseTicketError(c, err)
	}
	return c.JSON(http.StatusOK, toTicketJSON(ticket))
}

// 緊急度の変更を受ける
// URL の id が対象のチケット。成功したときは 200 と、変えたあとのチケットを返す
func (a *TicketAPI) Escalate(c echo.Context) error {
	var body changeSeverityJSON
	if err := c.Bind(&body); err != nil {
		return c.JSON(http.StatusBadRequest, messageJSON{Message: "送られた内容を読み取れませんでした。緊急度と理由を入力してください"})
	}
	ticket, err := a.severity.Execute(c.Request().Context(), accessToken(c), c.Param("id"), body.Reason, body.Severity)
	if err != nil {
		return writeChangeSeverityError(c, err)
	}
	return c.JSON(http.StatusOK, toTicketJSON(ticket))
}

// 担当を外して待ちに戻す依頼を受ける
// URL の id が対象のチケット。本文は使わない
// 成功したときは 200 と、待ちに戻したチケットを返す
func (a *TicketAPI) Release(c echo.Context) error {
	ticket, err := a.release.Execute(c.Request().Context(), accessToken(c), c.Param("id"))
	if err != nil {
		return writeReleaseError(c, err)
	}
	return c.JSON(http.StatusOK, toTicketJSON(ticket))
}

// 緊急度の変更で画面が送る JSON
type changeSeverityJSON struct {
	Severity int    `json:"severity"`
	Reason   string `json:"reason"`
}

// 申請者の一覧に出すチケット1件
type myTicketJSON struct {
	ID               string    `json:"id"`
	Title            string    `json:"title"`
	Severity         int       `json:"severity"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	RemainingMinutes int       `json:"remaining_minutes"`
	Overdue          bool      `json:"overdue"`
	OverdueMinutes   int       `json:"overdue_minutes"`
	AssigneeName     string    `json:"assignee_name"`
}

// 自分のチケットを、画面が読む JSON の形に写す
// Status は内部の型なので、文字列にしてから入れる
func toMyTicketJSON(ticket output.MyTicket) myTicketJSON {
	return myTicketJSON{
		ID:               ticket.ID,
		Title:            ticket.Title,
		Severity:         ticket.Severity,
		Status:           string(ticket.Status),
		CreatedAt:        ticket.CreatedAt,
		RemainingMinutes: ticket.RemainingMinutes,
		Overdue:          ticket.Overdue,
		OverdueMinutes:   ticket.OverdueMinutes,
		AssigneeName:     ticket.AssigneeName,
	}
}

// 緊急度を変えた記録1件
type severityChangeJSON struct {
	FromSeverity  int       `json:"from_severity"`
	ToSeverity    int       `json:"to_severity"`
	Reason        string    `json:"reason"`
	ChangedByName string    `json:"changed_by_name"`
	CreatedAt     time.Time `json:"created_at"`
}

// チケット詳細の画面に出す JSON
// claimed_at と closed_at は、まだ無いときは JSON から省く
type ticketDetailJSON struct {
	ID              string               `json:"id"`
	Title           string               `json:"title"`
	Description     string               `json:"description"`
	Severity        int                  `json:"severity"`
	Category        string               `json:"category"`
	CustomerID      string               `json:"customer_id"`
	CustomerName    string               `json:"customer_name"`
	Plan            string               `json:"plan"`
	Status          string               `json:"status"`
	AssigneeID      string               `json:"assignee_id"`
	AssigneeName    string               `json:"assignee_name"`
	PriorityScore   int                  `json:"priority_score"`
	CreatedAt       time.Time            `json:"created_at"`
	ClaimedAt       *time.Time           `json:"claimed_at,omitempty"`
	ClosedAt        *time.Time           `json:"closed_at,omitempty"`
	CloseComment    string               `json:"close_comment,omitempty"`
	WorkNotes       []workNoteJSON       `json:"work_notes"`
	SeverityChanges []severityChangeJSON `json:"severity_changes"`
}

// 対応メモの追加で画面が送る JSON
type workNoteRequestJSON struct {
	Body string `json:"body"`
}

// 詳細画面に出す対応メモ1件
type workNoteJSON struct {
	ID         string    `json:"id"`
	Body       string    `json:"body"`
	AuthorName string    `json:"author_name"`
	CreatedAt  time.Time `json:"created_at"`
}

// メモを保存した直後に返す JSON。どのチケットのメモかも付ける
type savedWorkNoteJSON struct {
	ID         string    `json:"id"`
	TicketID   string    `json:"ticket_id"`
	Body       string    `json:"body"`
	AuthorName string    `json:"author_name"`
	CreatedAt  time.Time `json:"created_at"`
}

// チケット詳細を、画面が読む JSON の形に写す
func toTicketDetailJSON(detail output.TicketDetail) ticketDetailJSON {
	//メモが 0 件でも null ではなく空の配列にする
	notes := make([]workNoteJSON, 0, len(detail.WorkNotes))
	for _, note := range detail.WorkNotes {
		notes = append(notes, workNoteJSON{
			ID:         note.ID,
			Body:       note.Body,
			AuthorName: note.AuthorName,
			CreatedAt:  note.CreatedAt,
		})
	}
	changes := make([]severityChangeJSON, 0, len(detail.SeverityChanges))
	for _, change := range detail.SeverityChanges {
		changes = append(changes, severityChangeJSON{
			FromSeverity:  change.FromSeverity,
			ToSeverity:    change.ToSeverity,
			Reason:        change.Reason,
			ChangedByName: change.ChangedByName,
			CreatedAt:     change.CreatedAt,
		})
	}
	body := ticketDetailJSON{
		ID:              detail.Ticket.ID,
		Title:           detail.Ticket.Title,
		Description:     detail.Ticket.Description,
		Severity:        detail.Ticket.Severity,
		Category:        string(detail.Ticket.Category),
		CustomerID:      detail.Ticket.CustomerID,
		CustomerName:    detail.CustomerName,
		Plan:            string(detail.Plan),
		Status:          string(detail.Ticket.Status),
		AssigneeID:      detail.Ticket.AssigneeID,
		AssigneeName:    detail.AssigneeName,
		PriorityScore:   detail.Ticket.PriorityScore,
		CreatedAt:       detail.Ticket.CreatedAt,
		CloseComment:    detail.Ticket.CloseComment,
		WorkNotes:       notes,
		SeverityChanges: changes,
	}
	//ゼロの時刻は「まだ担当が付いていない」なので、JSON には出さない
	if !detail.Ticket.ClaimedAt.IsZero() {
		claimedAt := detail.Ticket.ClaimedAt
		body.ClaimedAt = &claimedAt
	}
	//ゼロの時刻は「まだ完了していない」なので、JSON には出さない
	if !detail.Ticket.ClosedAt.IsZero() {
		closedAt := detail.Ticket.ClosedAt
		body.ClosedAt = &closedAt
	}
	return body
}

// 対応メモ追加の失敗を、画面が分かる HTTP の状態に分ける
func writeWorkNoteError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//この役割では書けない、または担当者以外が書こうとした。許されない操作なので 403
	case errors.Is(err, rule.ErrWorkNoteRole),
		errors.Is(err, rule.ErrWorkNoteAgent):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//対象のチケットが見つからないので 404
	case errors.Is(err, rule.ErrTicketNotFound):
		return c.JSON(http.StatusNotFound, messageJSON{Message: err.Error()})
	//完了したチケットには書けない。今の状態とぶつかるので 409
	case errors.Is(err, rule.ErrWorkNoteClosed):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	//メモの中身が空など。送り直しで直せるので 400
	case errors.Is(err, rule.ErrInvalidWorkNote):
		return c.JSON(http.StatusBadRequest, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "対応メモを保存できませんでした。しばらくしてから、もう一度試してください"})
	}
}

// チケット詳細の失敗を、画面が分かる HTTP の状態に分ける
func writeShowTicketError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//この人には見せないチケットなので 403
	case errors.Is(err, rule.ErrTicketHidden):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//対象のチケットが見つからないので 404
	case errors.Is(err, rule.ErrTicketNotFound):
		return c.JSON(http.StatusNotFound, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "チケットの詳細を返せませんでした。しばらくしてから、もう一度試してください"})
	}
}

// 自分のチケット一覧の失敗を、画面が分かる HTTP の状態に分ける
func writeMyTicketsError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//自分の一覧を見られるのは申請者だけなので 403
	case errors.Is(err, rule.ErrMyTicketsForbidden):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "チケットの一覧を返せませんでした。しばらくしてから、もう一度試してください"})
	}
}

// 完了で画面が送る JSON
type closeTicketJSON struct {
	Comment string `json:"comment"`
}

// 起票で画面が送る JSON
type createTicketJSON struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Severity    int    `json:"severity"`
}

// 起票、完了、緊急度の変更、待ちへの戻しのあとで返すチケット
// claimed_at と closed_at は、まだ無いときは JSON から省く
type ticketJSON struct {
	ID            string     `json:"id"`
	CustomerID    string     `json:"customer_id"`
	CreatedBy     string     `json:"created_by"`
	Title         string     `json:"title"`
	Description   string     `json:"description"`
	Category      string     `json:"category"`
	Severity      int        `json:"severity"`
	Status        string     `json:"status"`
	AssigneeID    string     `json:"assignee_id"`
	PriorityScore int        `json:"priority_score"`
	CreatedAt     time.Time  `json:"created_at"`
	ClaimedAt     *time.Time `json:"claimed_at,omitempty"`
	ClosedAt      *time.Time `json:"closed_at,omitempty"`
	CloseComment  string     `json:"close_comment,omitempty"`
}

// 内部のチケットを、画面が読む JSON の形に写す
func toTicketJSON(ticket entity.Ticket) ticketJSON {
	body := ticketJSON{
		ID:            ticket.ID,
		CustomerID:    ticket.CustomerID,
		CreatedBy:     ticket.CreatedBy,
		Title:         ticket.Title,
		Description:   ticket.Description,
		Category:      string(ticket.Category),
		Severity:      ticket.Severity,
		Status:        string(ticket.Status),
		AssigneeID:    ticket.AssigneeID,
		PriorityScore: ticket.PriorityScore,
		CreatedAt:     ticket.CreatedAt,
	}
	//ゼロの時刻は「まだ担当が付いていない」なので、JSON には出さない
	if !ticket.ClaimedAt.IsZero() {
		claimedAt := ticket.ClaimedAt
		body.ClaimedAt = &claimedAt
	}
	//ゼロの時刻は「まだ完了していない」なので、JSON には出さない
	if !ticket.ClosedAt.IsZero() {
		closedAt := ticket.ClosedAt
		body.ClosedAt = &closedAt
	}
	body.CloseComment = ticket.CloseComment
	return body
}

// 起票の失敗を、画面が分かる HTTP の状態に分ける
func writeCreateTicketError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//起票できるのは申請者だけなので 403
	case errors.Is(err, rule.ErrTicketApplicant):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//所属顧客がまだ無い。今の状態では起票できないので 409
	case errors.Is(err, rule.ErrCustomerRequired):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	//結びついている顧客が見つからないので 404
	case errors.Is(err, rule.ErrCustomerNotFound):
		return c.JSON(http.StatusNotFound, messageJSON{Message: err.Error()})
	//件名、詳細、種類、緊急度の値が違う。送り直しで直せるので 400
	case errors.Is(err, rule.ErrInvalidTitle),
		errors.Is(err, rule.ErrInvalidDescription),
		errors.Is(err, rule.ErrInvalidCategory),
		errors.Is(err, rule.ErrInvalidSeverity):
		return c.JSON(http.StatusBadRequest, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "チケットを起票できませんでした。しばらくしてから、もう一度試してください"})
	}
}

// 完了の失敗を、画面が分かる HTTP の状態に分ける
func writeCloseTicketError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//このチケットを完了できる人ではないので 403
	case errors.Is(err, rule.ErrCloseForbidden):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//対象のチケットが見つからないので 404
	case errors.Is(err, rule.ErrTicketNotFound):
		return c.JSON(http.StatusNotFound, messageJSON{Message: err.Error()})
	//対応中ではないチケットは完了できない。今の状態とぶつかるので 409
	case errors.Is(err, rule.ErrNotInProgress):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	//終了コメントの形が違う。送り直しで直せるので 400
	case errors.Is(err, rule.ErrInvalidCloseComment):
		return c.JSON(http.StatusBadRequest, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "チケットを完了できませんでした。しばらくしてから、もう一度試してください"})
	}
}

// 緊急度変更の失敗を、画面が分かる HTTP の状態に分ける
func writeChangeSeverityError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//この役割では変えられない、下げられない、上げられない。許されない操作なので 403
	case errors.Is(err, rule.ErrSeverityRole),
		errors.Is(err, rule.ErrSeverityLower),
		errors.Is(err, rule.ErrSeverityRaise):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//対象のチケットか、関係する顧客が見つからないので 404
	case errors.Is(err, rule.ErrTicketNotFound),
		errors.Is(err, rule.ErrCustomerNotFound):
		return c.JSON(http.StatusNotFound, messageJSON{Message: err.Error()})
	//完了したチケットの緊急度は変えられない。今の状態とぶつかるので 409
	case errors.Is(err, rule.ErrSeverityClosed):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	//緊急度や理由の値が違う、または今と同じ値。送り直しで直せるので 400
	case errors.Is(err, rule.ErrInvalidSeverity),
		errors.Is(err, rule.ErrInvalidSeverityReason),
		errors.Is(err, rule.ErrSeveritySame):
		return c.JSON(http.StatusBadRequest, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "緊急度を変更できませんでした。しばらくしてから、もう一度試してください"})
	}
}

// 待ちに戻す失敗を、画面が分かる HTTP の状態に分ける
func writeReleaseError(c echo.Context, err error) error {
	switch {
	//ログインしていないので 401
	case errors.Is(err, rule.ErrUnauthenticated):
		return c.JSON(http.StatusUnauthorized, messageJSON{Message: err.Error()})
	//このチケットを待ちに戻せる人ではないので 403
	case errors.Is(err, rule.ErrReleaseForbidden):
		return c.JSON(http.StatusForbidden, messageJSON{Message: err.Error()})
	//対象のチケットか、関係する顧客が見つからないので 404
	case errors.Is(err, rule.ErrTicketNotFound),
		errors.Is(err, rule.ErrCustomerNotFound):
		return c.JSON(http.StatusNotFound, messageJSON{Message: err.Error()})
	//対応中ではないチケットは待ちに戻せない。今の状態とぶつかるので 409
	case errors.Is(err, rule.ErrNotInProgress):
		return c.JSON(http.StatusConflict, messageJSON{Message: err.Error()})
	default:
		return c.JSON(http.StatusInternalServerError, messageJSON{Message: "チケットを待ちに戻せませんでした。しばらくしてから、もう一度試してください"})
	}
}
