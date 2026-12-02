package server

// ══════════════════════════════════════════════════════════════════════
// **سؤالُ العمولة عند الاستلام** (قرارُ المالك ٢٠٢٦-١٢-٠٢) — `orders/store_commission_ask.go`
// ══════════════════════════════════════════════════════════════════════

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/orders"
)

// storeCommissionBuildKey **أوّلُ نسخةِ كابتنٍ تسأل عن العمولة** — فهي وما فوقها لا تستلم بلا جواب.
const storeCommissionBuildKey = "drivers.commission_ask_build"

// storeCommissionRequired **أيُلزم هذا النداءُ بالجواب؟** — تطبيقُ الكابتن بنسخةٍ تعرف السؤال وحدَه.
func (s *Server) storeCommissionRequired(r *http.Request) bool {
	kind, build := requestAppBuild(r)
	min := s.settings.GetInt(r.Context(), storeCommissionBuildKey)
	return kind == "driver" && min > 0 && int64(build) >= int64(min)
}

// attachCommissionAsks **يُلحق السؤالَ بكلّ طلبٍ لم يُستلم بعد.**
func (s *Server) attachCommissionAsks(ctx context.Context, list []driverOrder) error {
	ids := []string{}
	for i := range list {
		st := list[i].Status
		if (st == orders.StAssigned || st == orders.StAtPickup) && list[i].ReturnTo == "" &&
			(list[i].Kind == orders.KindCustom || list[i].Kind == orders.KindMerchantDelivery) {
			ids = append(ids, list[i].ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	got, err := s.orders.CommissionAsks(ctx, s.pg, ids)
	if err != nil {
		return err
	}
	for i := range list {
		list[i].CommissionAsk = got[list[i].ID]
	}
	return nil
}

// handleFixStoreCommission **المكتبُ يصحّح جوابَ الكابتن** — بسببٍ إلزاميّ، والتدقيقُ في المعاملة نفسِها.
func (s *Server) handleFixStoreCommission(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !isUUID(id) {
		s.respondErr(w, httpx.ErrNotFound)
		return
	}
	req, err := decode[struct {
		Answer string `json:"answer"`
		Amount int64  `json:"amount"`
		Reason string `json:"reason"`
	}](r)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	ctx := r.Context()
	tx, err := s.pg.Begin(ctx)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	res, err := s.orders.FixStoreCommissionTx(ctx, tx, id,
		orders.CommissionAnswer{Answer: req.Answer, Amount: req.Amount}, clip(req.Reason, 300), userIDFrom(r))
	if err != nil {
		s.respondErr(w, err)
		return
	}
	if err := s.auditTx(ctx, tx, r, "finance.store_commission_fixed", "order", id, map[string]any{
		"number": res.Number, "from": res.From, "to": res.To, "amount": req.Amount, "reason": req.Reason,
		"driver_id": res.DriverID, "box_delta": res.BoxDelta, "store_debt": res.StoreDue,
	}); err != nil {
		s.respondErr(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		s.respondErr(w, err)
		return
	}
	s.touch("wallet", "ops")
	s.touchUser(res.DriverID, "wallet")
	httpx.JSON(w, http.StatusOK, res)
}

// handleMerchantUnpaidCommissions **«عمولات ما دفعها المتجر»** — لصفحة المتجر باللوحة.
func (s *Server) handleMerchantUnpaidCommissions(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !isUUID(id) {
		s.respondErr(w, httpx.ErrNotFound)
		return
	}
	rows, err := s.orders.UnpaidStoreCommissions(r.Context(), id)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"rows": rows})
}
