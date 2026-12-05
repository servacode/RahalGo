"use client";

/**
 * **«إخفاء كل الأصناف» / «إظهار كل الأصناف»** (قرار المالك ٢٠٢٦-١٢-٠٦) — للإدارة وحدها.
 *
 * زرّان بتأكيدٍ لكلّ منهما، ثمّ يُعاد تحميل القائمة. لا يمسّ سعراً ولا مالاً.
 */

import { useState } from "react";
import { getMessages, defaultLocale, errorText, fmtNum } from "@rahalgo/i18n";
import { Button, Confirm } from "@rahalgo/ui";
import { api } from "@/lib/api";
import { fill } from "@/lib/customer/texts";

const P = getMessages(defaultLocale).admin.merchantProfile;

export default function BulkAvailability({ merchantId, onDone }: { merchantId: string; onDone: () => void }) {
  const [ask, setAsk] = useState<boolean | null>(null);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState("");
  const [err, setErr] = useState("");

  const run = async () => {
    if (ask === null) return;
    setBusy(true);
    setErr("");
    try {
      const r = await api<{ changed: number }>(`/api/v1/admin/merchants/${merchantId}/menu/availability`, {
        method: "POST",
        body: JSON.stringify({ available: ask }),
      });
      setMsg(fill(P.bulkDone, { n: fmtNum(r.changed) }));
      setAsk(null);
      onDone();
    } catch (e) {
      setErr(errorText(e));
      setAsk(null);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-wrap items-center gap-2" data-testid="admin-bulk-availability">
      <Button size="sm" variant="secondary" onClick={() => setAsk(false)} disabled={busy}>
        {P.hideAll}
      </Button>
      <Button size="sm" variant="secondary" onClick={() => setAsk(true)} disabled={busy}>
        {P.showAll}
      </Button>
      {msg && <span className="text-sm text-success">{msg}</span>}
      {err && <span className="text-sm text-danger">{err}</span>}
      <Confirm
        open={ask !== null}
        title={ask ? P.showAllTitle : P.hideAllTitle}
        body={ask ? P.showAllBody : P.hideAllBody}
        confirmLabel={ask ? P.showAll : P.hideAll}
        tone={ask ? "primary" : "danger"}
        busy={busy}
        onConfirm={() => void run()}
        onCancel={() => setAsk(null)}
      />
    </div>
  );
}
