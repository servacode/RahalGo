package server

// **الزبون يمسح سجلَّ طلباته من عنده** (قرارُ المالك ٢٠٢٦-١٢-٠٧).
//
//	POST /my/orders/{id}/hide          ← طلبٌ واحدٌ منتهٍ
//	POST /my/orders/hide-finished      ← كلُّ المنتهي — يردّ {hidden: العدد}
//
// الإخفاءُ من جهة الزبون وحدَها: قائمتُه (`GET /my/orders`) وصفحةُ الطلب (`GET /my/orders/{id}`
// تردّ ٤٠٤ لما أخفاه). **الصفُّ باقٍ** والإدارةُ والمتجرُ والكابتنُ والدفترُ والتقاريرُ والبطاقةُ والنقاطُ
// تراه كما كان. **والجاري يُردّ بـ٤٠٩ `order_not_finished`.** ولا استرجاع.

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/servacode/rahalgo/backend/internal/httpx"
)

func (s *Server) handleHideMyOrder(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := s.orders.HideFinishedForCustomer(r.Context(), userIDFrom(r), id); err != nil {
		s.respondErr(w, err)
		return
	}
	s.audit(r, "customer.order_hidden", "order", id, map[string]any{"scope": "single"})
	httpx.JSON(w, http.StatusOK, map[string]any{"hidden": 1})
}

func (s *Server) handleHideMyFinishedOrders(w http.ResponseWriter, r *http.Request) {
	n, err := s.orders.HideAllFinishedForCustomer(r.Context(), userIDFrom(r))
	if err != nil {
		s.respondErr(w, err)
		return
	}
	if n > 0 {
		s.audit(r, "customer.orders_hidden_all", "user", userIDFrom(r), map[string]any{"count": n})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"hidden": n})
}
