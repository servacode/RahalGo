package orders

// ══════════════════════════════════════════════════════════════════════
// **«ادفع الأجرة من محفظتي»** — الطرفُ الآخر يدفع أجرةَ التوصيل من محفظته (قرارُ المالك ٢٠٢٦-١١-٢٨)
// ══════════════════════════════════════════════════════════════════════
//
// الطرفُ الآخر (`party_live.go`) **إذا هو اللي بيدفع الأجرة نقداً للكابتن حيث يقف** — مستلمُ توصيلةٍ
// `fee_payer = recipient`، أو مستلمُ «إحضار» عند الاستلام، أو طرفُ أمانة البوت الذي يدفع عند مكانه — **ورصيدُ
// محفظته يكفي الأجرةَ كلَّها**، يقدر يدفعها من التطبيق. **والبضاعةُ لا تدخل أبداً** — الأجرةُ وحدَها.
//
// # المحاسبةُ نفسُها تبعُ «المتجر يدفع من محفظته» (`debitMerchantWallet`)
//
//	قيدُ `order_payment` سالبٌ من محفظته بمرجع الطلب
//	`wallet_paid` += الأجرة · `cash_due` −= الأجرة ⇒ **الكابتنُ لا يقبض شيئاً** (`collectMerchantDeliveryCash`
//	                                                   يقيّد `cash_due` وحدَه، وصار صفراً)
//	التسليمُ ⇒ أجرُ الكابتن كاملاً (`payDriver`) والباقي للخزينة (`creditTreasury` تقرأ المدفوعَ من القيد)
//
// **والفرقُ الوحيدُ عن المتجر: لمن يُردّ.** `party_fee_paid_by` يقول من دفع — فالإلغاءُ يردّ له هو
// (`settleMerchantDelivery`)، وتعديلُ المكتب للأجرة يردّ له النقصَ أو يُبقي الزيادةَ نقداً عند الكابتن
// (`feeEditMerchantDeliveryTx`).
//
// # ومرّةً واحدة
//
// **قفلُ صفّ الطلب ثمّ صفّ المحفظة** في معاملةٍ واحدة، و`party_fee_paid_by` يُكتب معها — فضغطتان أو إعادةُ
// إرسالٍ تقرآن الثانيةَ بعد أن كُتبت الأولى، **فتردّ «مدفوعة» بلا خصمٍ ثانٍ.** ولا دفعَ جزئيّ.

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/notifications"
	"github.com/servacode/rahalgo/backend/internal/wallet"
)

var (
	// ErrPartyFeeNotPayable **ليس هو دافعَ الأجرة، أو الطلبُ انتهى أو سُلّم، أو لا أجرةَ تُدفع.**
	ErrPartyFeeNotPayable = httpx.NewError(http.StatusConflict,
		"party_fee_not_payable", "errors.party_fee_not_payable")
	// ErrPartyFeeAlreadyPaid **الأجرةُ مدفوعةٌ من قبل** — نقداً للكابتن أو من محفظة غيره.
	ErrPartyFeeAlreadyPaid = httpx.NewError(http.StatusConflict,
		"party_fee_already_paid", "errors.party_fee_already_paid")
	// ErrPartyFeeInsufficient **رصيدُه لا يكفي الأجرةَ كلَّها** — ولا دفعَ جزئيّ من هنا.
	ErrPartyFeeInsufficient = httpx.NewError(http.StatusPaymentRequired,
		"party_fee_insufficient", "errors.party_fee_insufficient")
)

// PartyPaysFee **أهو دافعُ الأجرة نقداً حيث يقف؟** — توصيلةٌ (متجرٌ أو واتساب) وحدَها؛ الأمانةُ من التطبيق
// يدفعها صاحبُ الطلب.
//
// **الدافعُ يدفع حيث يقف** (`cashAtPickup`): يُقبض عند الاستلام ⇒ الطرفُ لازم يكون عند الاستلام، وإلّا عند
// التسليم. و`merchant_cash` بلا متجرٍ مربوط وحدَه (أمانةُ البوت) — بمتجرٍ هو المتجرُ نفسُه.
func PartyPaysFee(kind, payer, mode, role, merchantID string) bool {
	if kind != KindMerchantDelivery {
		return false
	}
	switch payer {
	case FeePayerRecipient:
	case FeePayerMerchantCash:
		if merchantID != "" {
			return false
		}
	default:
		return false
	}
	return cashAtPickup(payer, mode) == (role != PartyDropoff)
}

// PartyFeeResult **ما وقع** — المبلغُ، وهل كان مدفوعاً من قبلُ (إعادةُ إرسال).
type PartyFeeResult struct {
	Amount  int64
	Already bool
}

// partyFeeEventNote **سطرُ السجلّ للمكتب** — حالُه قبلُ وبعدُ واحدة.
func partyFeeEventNote(amount int64) string {
	return fmt.Sprintf("المستلم دفع أجرة التوصيل %s ل.س من محفظته بالتطبيق — الكابتن لا يقبض الأجرة",
		groupDigits(amount))
}

// PayFeeFromPartyWallet **يخصم الأجرةَ من محفظة الطرف** — ذرّيّاً ومرّةً واحدة. `role` من بطاقته
// (`server.partyFind` تحقّق أنّه الطرفُ فعلاً).
func (s *Service) PayFeeFromPartyWallet(ctx context.Context, orderID, partyUserID, role string) (PartyFeeResult, error) {
	var res PartyFeeResult
	var number int64
	var driverID *string
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var kind, status, payer, mode, merchantID, paidBy string
		var fee, cashDue, walletPaid int64
		var closed, delivered, pickedUp bool
		err := tx.QueryRow(ctx, `
			SELECT kind, status, COALESCE(fee_payer, ''), COALESCE(delivery_mode, ''),
			       COALESCE(merchant_id::text, ''), COALESCE(party_fee_paid_by::text, ''),
			       delivery_fee, cash_due, wallet_paid, number, driver_id::text,
			       closed_at IS NOT NULL, delivered_at IS NOT NULL, picked_up_at IS NOT NULL
			  FROM orders WHERE id = $1 FOR UPDATE`, orderID).
			Scan(&kind, &status, &payer, &mode, &merchantID, &paidBy, &fee, &cashDue, &walletPaid,
				&number, &driverID, &closed, &delivered, &pickedUp)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		// **مرّةً واحدة**: دفعها هو ⇒ نفسُ الجواب بلا خصم (ضغطتان أو إعادةُ إرسال).
		if paidBy == partyUserID {
			res.Already = true
			res.Amount = walletPaid
			return nil
		}
		if paidBy != "" || walletPaid > 0 {
			return ErrPartyFeeAlreadyPaid
		}
		if closed || delivered || terminal(status) || !PartyPaysFee(kind, payer, mode, role, merchantID) {
			return ErrPartyFeeNotPayable
		}
		// **ويُقبض عند الاستلام ⇒ بعد الاستلام فات وقتُه** (الكابتنُ قبضها أو كان لازم يقبضها).
		if role != PartyDropoff && pickedUp {
			return ErrPartyFeeNotPayable
		}
		// **ونقدٌ قُبض فعلاً** (عند الاستلام) ⇒ مدفوعة.
		got, err := merchantDeliveryCollected(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if got > 0 {
			return ErrPartyFeeAlreadyPaid
		}
		// **الأجرةُ وحدَها** — `cash_due` هو ما يقبضه الكابتنُ عنها، ولا يتجاوز الأجرة (البضاعةُ خارجَها).
		amount := cashDue
		if amount > fee {
			amount = fee
		}
		if amount <= 0 {
			return ErrPartyFeeNotPayable
		}
		// **قفلُ صفّ المحفظة قبل قراءة المتاح** — دفعتان متزامنتان لطلبين لا تقرآن الرصيدَ نفسَه.
		if _, err := tx.Exec(ctx, `INSERT INTO wallets (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`,
			partyUserID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM wallets WHERE user_id = $1 FOR UPDATE`, partyUserID); err != nil {
			return err
		}
		avail, err := s.wallet.AvailableTx(ctx, tx, partyUserID)
		if err != nil {
			return err
		}
		if avail < amount {
			return ErrPartyFeeInsufficient
		}
		actor := partyUserID
		if _, err := s.wallet.ApplyTx(ctx, tx, partyUserID, -amount, "order_payment", orderID,
			"أجرة توصيل دفعتها من محفظتك", &actor); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE orders SET wallet_paid = wallet_paid + $2, cash_due = cash_due - $2,
			       party_fee_paid_by = $3, party_fee_paid_at = now(), updated_at = now()
			 WHERE id = $1`, orderID, amount, partyUserID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO order_events (order_id, from_status, to_status, actor_id, note, driver_id)
			VALUES ($1, $2, $2, $3, $4, $5)`, orderID, status, partyUserID, partyFeeEventNote(amount),
			driverID); err != nil {
			return err
		}
		res.Amount = amount
		return nil
	})
	if err != nil || res.Already {
		return res, err
	}
	if o, err := s.GetByID(ctx, orderID); err == nil {
		s.publishOrder(o)
	}
	s.publishWalletsOf(ctx, orderID)
	// **والكابتنُ يُخبَر** — ربّما قرأ «اقبض من المستلم» قبلها.
	if driverID != nil && s.notify != nil {
		s.notify.Notify(ctx, notifications.Input{
			UserID: *driverID, Kind: notifications.KindOrder,
			Title:  "أجرة التوصيل مدفوعة — لا تقبضها",
			Body:   fmt.Sprintf("#%d — المستلم دفع الأجرة من محفظته", number),
			Entity: "order", EntityID: orderID,
			Apps: []string{notifications.AppDriver},
		})
	}
	return res, nil
}

// refundPartyFee **يردّ أجرةَ الطرف لمحفظته هو** — قيدُ `refund` بمرجع الطلب، كردّ المتجر تماماً.
func (s *Service) refundPartyFee(ctx context.Context, q wallet.Querier, orderID, partyUserID string,
	amount int64, actorID string, out *settled) error {
	if amount <= 0 {
		return nil
	}
	var actor *string
	if actorID != "" {
		actor = &actorID
	}
	if _, err := s.wallet.ApplyTx(ctx, q, partyUserID, amount, "refund", orderID,
		"استرجاعُ أجرة توصيلةٍ دفعتها من محفظتك ولم تُسلَّم", actor); err != nil {
		return err
	}
	if out != nil {
		out.credit(partyUserID, amount, t.refunded2, notifications.AppCustomer)
	}
	return nil
}
