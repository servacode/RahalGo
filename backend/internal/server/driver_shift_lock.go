package server

// ══════════════════════════════════════════════════════════════════════
// **الدوام ما بيتسكّر قبل نهاية دوام المنصّة** — قرارُ المالك ٢٠٢٦-١٢-٠١
// ══════════════════════════════════════════════════════════════════════
//
// «السائق مايقدر يسكر دوامه بوقت الدوام الى لنهاية الدوام يعني يفتحه ببداية دوام المنصة ومايتسكر
// لنهاية دوام المنصة». وسؤالاه:
//
//	ظرف (حادث، مرض)  ← «العمليات تسكر» من اللوحة متل قبل (`handleAdminEndShift`)، والكابتن «يرسل
//	                    طلب والادارة تقبل اغلاق الدوام» — `driver_shift_close_requests`.
//	تسجيل الخروج      ← «ينمنع ايضا» — نفس المنع (`via = logout`).
//
// **المنع بالسيرفر** فبيشمل النسخ القديمة. والقفل بس لمّا المنصّة مفتوحة بجدولٍ معروفة نهايتُه
// (`NextCloseAt`) — المنصّة المسكّرة بالزرّ أو الموقوفة ما بتقفل حدا، والمفتوحة بلا جدول ما إلها
// نهاية نستنّاها.
//
// **وما بيمنع** الطوارئ والحادث وترك الطلب وحذف الحساب — كلّها بتسكّر من مكانها كما كانت.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/servacode/rahalgo/backend/internal/authz"
	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/notifications"
	"github.com/servacode/rahalgo/backend/internal/shifts"
)

var (
	errShiftLocked          = httpx.NewError(http.StatusConflict, "shift_locked", "errors.shift_locked")
	errShiftCloseReason     = httpx.NewError(http.StatusUnprocessableEntity, "shift_close_reason", "errors.shift_close_reason")
	errShiftNotLocked       = httpx.NewError(http.StatusConflict, "shift_not_locked", "errors.shift_not_locked")
	errShiftRequestNotFound = httpx.NewError(http.StatusNotFound, "shift_request_not_found", "errors.shift_request_not_found")
)

// shiftLockUntil **لإيمتى دوامُ الكابتن مقفول** — نهايةُ فترة المنصّة الجارية، أو `nil` إذا مو مقفول.
func (s *Server) shiftLockUntil(ctx context.Context) *time.Time {
	if s.platform == nil {
		return nil
	}
	st, err := s.platform.State(ctx, s.pg)
	if err != nil || !st.OrderingAvailable || st.NextCloseAt == nil {
		return nil
	}
	return st.NextCloseAt
}

// shiftCloseReq **طلبُ السكّر كما يراه الكابتن واللوحة.**
type shiftCloseReq struct {
	ID        string     `json:"id"`
	Status    string     `json:"status"`
	Reason    string     `json:"reason"`
	Note      string     `json:"note,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	DecidedAt *time.Time `json:"decided_at,omitempty"`
}

// latestShiftCloseReq **آخرُ طلبٍ للكابتن من ١٢ ساعة** — المعلّق أو قرارُه الأخير.
func (s *Server) latestShiftCloseReq(ctx context.Context, driverID string) (*shiftCloseReq, error) {
	var q shiftCloseReq
	var note *string
	err := s.pg.QueryRow(ctx, `
		SELECT id::text, status, reason, note, created_at, decided_at
		  FROM driver_shift_close_requests
		 WHERE driver_id = $1 AND created_at > now() - interval '12 hours'
		 ORDER BY (status = 'pending') DESC, created_at DESC LIMIT 1`, driverID).
		Scan(&q.ID, &q.Status, &q.Reason, &note, &q.CreatedAt, &q.DecidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if note != nil {
		q.Note = *note
	}
	return &q, nil
}

// shiftLockedErr **خطأ المنع ومعه الساعة والطلب المعلّق** — الشاشة بتكتب «لحد الساعة كذا».
func (s *Server) shiftLockedErr(ctx context.Context, driverID string, until time.Time) error {
	e := *errShiftLocked
	e.Details = map[string]any{"until": until.Format(time.RFC3339)}
	// **والطلبُ المعلّق نصُّ JSON لا كائن** — التطبيقات القديمة بتقرأ التفاصيل نصوصاً بس، وكائنٌ
	// فيها كان يقلب الخطأ كلّه «internal».
	if q, err := s.latestShiftCloseReq(ctx, driverID); err == nil && q != nil && q.Status == "pending" {
		if b, err := json.Marshal(q); err == nil {
			e.Details["request"] = string(b)
		}
	}
	return &e
}

// driverShiftCloseBlocked **أيُمنع هالسكّر؟** — الكابتن بدوامه والمنصّة مفتوحة لساعة معروفة.
//
// يرجع `true` ومعه الخطأ اللي لازم ينردّ (المنع نفسه أو عطب القراءة).
func (s *Server) driverShiftCloseBlocked(ctx context.Context, driverID string) (bool, error) {
	until := s.shiftLockUntil(ctx)
	if until == nil {
		return false, nil
	}
	var onShift bool
	if err := s.pg.QueryRow(ctx, `SELECT on_shift FROM users WHERE id = $1`, driverID).Scan(&onShift); err != nil {
		return true, err
	}
	if !onShift {
		return false, nil
	}
	return true, s.shiftLockedErr(ctx, driverID, *until)
}

// handleDriverShiftCloseRequestGet `GET /driver/shift/close-request` — القفل وآخر طلب.
func (s *Server) handleDriverShiftCloseRequestGet(w http.ResponseWriter, r *http.Request) {
	uid := userIDFrom(r)
	q, err := s.latestShiftCloseReq(r.Context(), uid)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	out := map[string]any{"locked": false, "request": q}
	if until := s.shiftLockUntil(r.Context()); until != nil {
		out["locked"], out["until"] = true, until.Format(time.RFC3339)
	}
	httpx.JSON(w, http.StatusOK, out)
}

// handleDriverShiftCloseRequest `POST /driver/shift/close-request` — `{"reason": "…"}`. والمعلّقُ
// يرجع نفسه بلا صفّ تاني.
func (s *Server) handleDriverShiftCloseRequest(w http.ResponseWriter, r *http.Request) {
	req, err := decode[struct {
		Reason string `json:"reason"`
	}](r)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if n := len([]rune(reason)); n < 2 || n > 500 {
		s.respondErr(w, errShiftCloseReason)
		return
	}
	ctx := r.Context()
	uid := userIDFrom(r)
	locked, why := s.driverShiftCloseBlocked(ctx, uid)
	if !locked {
		s.respondErr(w, errShiftNotLocked)
		return
	}
	if ae := (*httpx.AppError)(nil); !errors.As(why, &ae) || ae.Code != errShiftLocked.Code {
		s.respondErr(w, why)
		return
	}
	var id string
	err = s.pg.QueryRow(ctx, `
		INSERT INTO driver_shift_close_requests (driver_id, reason) VALUES ($1, $2)
		ON CONFLICT (driver_id) WHERE status = 'pending' DO NOTHING
		RETURNING id::text`, uid, reason).Scan(&id)
	created := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.respondErr(w, err)
		return
	}
	q, err := s.latestShiftCloseReq(ctx, uid)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	if created && s.notify != nil {
		var name string
		_ = s.pg.QueryRow(ctx, `SELECT COALESCE(full_name, '') FROM users WHERE id = $1`, uid).Scan(&name)
		s.notify.NotifyCaps(ctx, []string{string(authz.DriversManage)}, notifications.Input{
			Kind: notifications.KindAccount, Title: "طلب سكّر دوام",
			Body:   strings.TrimSpace(name + ": " + reason),
			Entity: "shift_close_request", EntityID: id, Href: "/dashboard/shift-requests",
		})
	}
	if created {
		s.audit(r, "driver.shift_close_requested", "user", uid, map[string]any{"reason": reason})
	}
	s.touch("drivers", "ops")
	httpx.JSON(w, http.StatusOK, map[string]any{"request": q})
}

// handleDriverShiftCloseRequestCancel `DELETE /driver/shift/close-request` — يلغي المعلّق.
func (s *Server) handleDriverShiftCloseRequestCancel(w http.ResponseWriter, r *http.Request) {
	uid := userIDFrom(r)
	if _, err := s.pg.Exec(r.Context(), `
		UPDATE driver_shift_close_requests SET status = 'cancelled', decided_at = now()
		 WHERE driver_id = $1 AND status = 'pending'`, uid); err != nil {
		s.respondErr(w, err)
		return
	}
	s.touch("drivers", "ops")
	httpx.JSON(w, http.StatusOK, map[string]any{"cancelled": true})
}

// handleAdminShiftCloseRequests `GET /admin/shift-close-requests?status=pending|all`.
func (s *Server) handleAdminShiftCloseRequests(w http.ResponseWriter, r *http.Request) {
	all := r.URL.Query().Get("status") == "all"
	rows, err := s.pg.Query(r.Context(), `
		SELECT q.id::text, q.status, q.reason, COALESCE(q.note, ''), q.created_at, q.decided_at,
		       u.id::text, COALESCE(u.full_name, ''), COALESCE(u.phone::text, ''), u.on_shift,
		       (SELECT count(*) FROM orders o WHERE o.driver_id = u.id AND o.closed_at IS NULL),
		       COALESCE(d.full_name, '')
		  FROM driver_shift_close_requests q
		  JOIN users u ON u.id = q.driver_id
		  LEFT JOIN users d ON d.id = q.decided_by
		 WHERE ($1 OR q.status = 'pending') AND q.created_at > now() - interval '7 days'
		 ORDER BY (q.status = 'pending') DESC, q.created_at DESC LIMIT 200`, all)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	defer rows.Close()
	type item struct {
		shiftCloseReq
		DriverID     string `json:"driver_id"`
		DriverName   string `json:"driver_name"`
		DriverPhone  string `json:"driver_phone"`
		OnShift      bool   `json:"on_shift"`
		ActiveOrders int    `json:"active_orders"`
		DecidedBy    string `json:"decided_by,omitempty"`
	}
	list := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ID, &it.Status, &it.Reason, &it.Note, &it.CreatedAt, &it.DecidedAt,
			&it.DriverID, &it.DriverName, &it.DriverPhone, &it.OnShift, &it.ActiveOrders, &it.DecidedBy); err != nil {
			s.respondErr(w, err)
			return
		}
		list = append(list, it)
	}
	if err := rows.Err(); err != nil {
		s.respondErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"requests": list})
}

// handleAdminShiftCloseDecide `POST /admin/shift-close-requests/{id}/approve|reject` — `{"note": "…"}`.
// **والقبول بيسكّر الدوام** متل «إنهاء الدوام» من اللوحة (ولا يُسكَّر وبيده طلب حيّ).
func (s *Server) handleAdminShiftCloseDecide(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if !isUUID(id) {
			s.respondErr(w, errShiftRequestNotFound)
			return
		}
		req, err := decode[struct {
			Note string `json:"note"`
		}](r)
		if err != nil {
			s.respondErr(w, err)
			return
		}
		ctx := r.Context()
		note := strings.TrimSpace(req.Note)
		var driverID string
		if err := s.pg.QueryRow(ctx, `
			SELECT driver_id::text FROM driver_shift_close_requests WHERE id = $1 AND status = 'pending'`,
			id).Scan(&driverID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				s.respondErr(w, errShiftRequestNotFound)
				return
			}
			s.respondErr(w, err)
			return
		}
		status := "rejected"
		if approve {
			status = "approved"
			var open int
			if err := s.pg.QueryRow(ctx,
				`SELECT count(*) FROM orders WHERE driver_id = $1 AND closed_at IS NULL`, driverID).Scan(&open); err != nil {
				s.respondErr(w, err)
				return
			}
			if open > 0 {
				s.respondErr(w, errDriverHasOpenOrders)
				return
			}
		}
		tag, err := s.pg.Exec(ctx, `
			UPDATE driver_shift_close_requests
			   SET status = $2, decided_at = now(), decided_by = $3, note = NULLIF($4, '')
			 WHERE id = $1 AND status = 'pending'`, id, status, userIDFrom(r), note)
		if err != nil {
			s.respondErr(w, err)
			return
		}
		if tag.RowsAffected() == 0 {
			s.respondErr(w, errShiftRequestNotFound)
			return
		}
		title, body := "انرفض طلب سكّر دوامك", note
		if approve {
			if _, err := shifts.Close(ctx, s.pg, driverID, shifts.ReasonOps); err != nil {
				s.respondErr(w, err)
				return
			}
			title = "انقبل طلب سكّر دوامك"
			if body == "" {
				body = "دوامك تسكّر. الله يعطيك العافية"
			}
		}
		if s.notify != nil {
			s.notify.Notify(ctx, notifications.Input{
				UserID: driverID, Kind: notifications.KindAccount, Title: title, Body: body,
				Entity: "shift_close_request", EntityID: id, Href: "/portal",
				Apps: []string{notifications.AppDriver},
			})
		}
		action := "ops.shift_close_rejected"
		if approve {
			action = "ops.shift_close_approved"
		}
		s.audit(r, action, "user", driverID, map[string]any{"request": id, "note": note})
		s.touch("order", "ops")
		s.touch("drivers", "ops")
		s.touchUser(driverID, "shift")
		httpx.JSON(w, http.StatusOK, map[string]any{"status": status})
	}
}
