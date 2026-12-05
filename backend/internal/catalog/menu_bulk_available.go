package catalog

// ══════════════════════════════════════════════════════════════════════
// إخفاء كل أصناف متجر أو إظهارها دفعة واحدة (قرار المالك ٢٠٢٦-١٢-٠٦)
// ══════════════════════════════════════════════════════════════════════
//
// للإدارة وحدها. لا يمسّ سعراً ولا مالاً: عمود `available` فقط، وهو نفسه ما يقلبه
// مفتاح «متوفر / غير متوفر» لكل صنف في المحرّر.

import (
	"context"
)

// SetAllItemsAvailable يضبط توفّر كل أصناف متجر واحد، ويُرجع عدد الأصناف التي تغيّرت فعلاً.
// ما كان على الحالة المطلوبة أصلاً لا يُلمس (ولا يتغيّر وقت تعديله).
func (s *Service) SetAllItemsAvailable(ctx context.Context, actorID, merchantID string, available bool, ip string) (int64, error) {
	if _, err := s.merchantByID(ctx, merchantID); err != nil {
		return 0, err
	}
	tag, err := s.db.Exec(ctx, `
		UPDATE menu_items
		   SET available  = $2,
		       photo_hold = false,
		       updated_at = now()
		 WHERE merchant_id = $1 AND available IS DISTINCT FROM $2`, merchantID, available)
	if err != nil {
		return 0, err
	}
	changed := tag.RowsAffected()
	s.auditDetail(ctx, actorID, "admin.menu_bulk_availability", "merchant", merchantID, ip,
		map[string]any{"merchant_id": merchantID, "available": available, "changed": changed})
	return changed, nil
}
