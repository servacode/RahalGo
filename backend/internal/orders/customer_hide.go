package orders

import (
	"context"
	"net/http"

	"github.com/servacode/rahalgo/backend/internal/httpx"
)

// **مسحُ الزبون سجلَّ طلباته من عنده** (قرارُ المالك ٢٠٢٦-١٢-٠٧).
//
// الإخفاءُ **من قائمة الزبون وصفحته وحدَهما** (`orders.customer_hidden_at`): الصفُّ باقٍ،
// **والإدارةُ والمتجرُ والكابتنُ والدفترُ والتقاريرُ وبطاقةُ الختم والنقاطُ والتقييمُ
// والشكاوى** ترى الطلبَ كما كان. **ولا حذفَ ولا استرجاع.**
//
// **والطلبُ الجاري لا يُخفى أبداً** — الزبونُ يتابعه.

// ErrOrderNotFinished طلبٌ جارٍ لا يُمسح.
var ErrOrderNotFinished = httpx.NewError(http.StatusConflict, "order_not_finished", "errors.order_not_finished")

// HideFinishedForCustomer يخفي **طلباً واحداً منتهياً** عن صاحبه. وطلبُ غيره ← غيرُ موجود.
// **وإخفاءُ المخفيِّ مرّةً ثانيةً ينجح بلا أثر** (ضغطتان).
func (s *Service) HideFinishedForCustomer(ctx context.Context, customerID, orderID string) error {
	if !validUUID(orderID) || !validUUID(customerID) {
		return httpx.ErrNotFound
	}
	var status string
	if err := s.db.QueryRow(ctx,
		`SELECT status FROM orders WHERE id = $1::uuid AND customer_id = $2::uuid`,
		orderID, customerID).Scan(&status); err != nil {
		return httpx.ErrNotFound
	}
	if !terminal(status) {
		return ErrOrderNotFinished
	}
	_, err := s.db.Exec(ctx, `UPDATE orders SET customer_hidden_at = now()
		WHERE id = $1::uuid AND customer_id = $2::uuid AND customer_hidden_at IS NULL`, orderID, customerID)
	return err
}

// HideAllFinishedForCustomer يخفي **كلَّ طلباته المنتهيةِ الظاهرة** ويردّ عددَها.
func (s *Service) HideAllFinishedForCustomer(ctx context.Context, customerID string) (int64, error) {
	if !validUUID(customerID) {
		return 0, nil
	}
	tag, err := s.db.Exec(ctx, `UPDATE orders SET customer_hidden_at = now()
		WHERE customer_id = $1::uuid AND customer_hidden_at IS NULL AND status = ANY($2)`,
		customerID, TerminalStatuses())
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// IsHiddenFromCustomer **أمسحه الزبونُ من سجلّه؟** — لصفحة الطلب عنده.
func (s *Service) IsHiddenFromCustomer(ctx context.Context, orderID string) (bool, error) {
	var hidden bool
	err := s.db.QueryRow(ctx, `SELECT customer_hidden_at IS NOT NULL FROM orders WHERE id = $1::uuid`, orderID).Scan(&hidden)
	return hidden, err
}
