-- ======================================================================
-- Money model 2 is the only model (owner decision 2026-12-11)
-- ======================================================================
--
-- Every new order is stamped money_model = 2 (goods outside every account):
-- the only money that enters the books from a captain is the store
-- commission and the delivery fee. The switch finance.goods_outside is
-- deleted. Existing orders keep the model stamped on them: nothing is
-- rewritten.
DELETE FROM app_settings WHERE key = 'finance.goods_outside';
