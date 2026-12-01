"use client";

/**
 * **طلباتُ سكّر الدوام** — الكابتنُ لا يسكّر دوامه قبل نهاية ساعات المنصّة، فيرسل طلباً بسببٍ
 * والإدارةُ تقبل (فيُغلق دوامُه) أو ترفض (قرارُ المالك ٢٠٢٦-١٢-٠١).
 *
 * المنتظرُ أوّلاً ككروت، وتبديلٌ لآخر ٧ أيّامٍ بشاراتِ الحالة. والقبولُ يرفضه الخادمُ ما دام بيد
 * الكابتن طلبٌ حيّ — فيُقال ذلك على الكرت قبل الضغط. والأزرارُ بقدرة `drivers.manage`.
 */

import { useState } from "react";
import { getMessages, defaultLocale, fmtDateTime, fmtNum, fmtSince, errorText } from "@rahalgo/i18n";
import {
  AdminEmpty,
  Alert,
  Badge,
  Button,
  Chips,
  PageContainer,
  LoadingState,
  ReloadState,
  Textarea,
  useLiveData,
  IconHourglass,
  IconPhone,
  IconStatus,
  IconSuccess,
} from "@rahalgo/ui";
import { api } from "@/lib/api";
import { useCanCall } from "@/lib/policy";
import { PageHero } from "@/components/admin/PageHero";

const T = getMessages(defaultLocale).admin.shiftRequests;

type Status = "pending" | "approved" | "rejected" | "cancelled";
type View = "pending" | "all";

interface Req {
  id: string;
  status: Status;
  reason: string;
  note?: string;
  created_at: string;
  decided_at?: string;
  driver_id: string;
  driver_name: string;
  driver_phone: string;
  on_shift: boolean;
  active_orders: number;
  decided_by?: string;
}

const variantOf = (s: Status) =>
  s === "pending" ? "warning" : s === "approved" ? "success" : s === "rejected" ? "danger" : "neutral";

export default function ShiftRequestsPage() {
  const canCall = useCanCall();
  const canManage = canCall("POST", "/shift-close-requests/{id}/approve");
  const [view, setView] = useState<View>("pending");
  const [busyId, setBusyId] = useState("");
  const [notes, setNotes] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState<{ tone: "success" | "error"; text: string } | null>(null);

  const key = view;
  const list = useLiveData<{ key: string; requests: Req[] }>(
    async () => {
      const r = await api<{ requests: Req[] }>(`/api/v1/admin/shift-close-requests?status=${view}`);
      return { requests: r.requests ?? [], key };
    },
    ["drivers"],
    [key],
  );
  const fresh = list.data && list.data.key === key ? list.data : null;
  const rows = fresh?.requests ?? [];

  async function decide(r: Req, action: "approve" | "reject") {
    if (busyId) return;
    setBusyId(r.id);
    setMsg(null);
    try {
      const note = (notes[r.id] ?? "").trim();
      await api(`/api/v1/admin/shift-close-requests/${r.id}/${action}`, {
        method: "POST",
        body: JSON.stringify(note ? { note } : {}),
      });
      setMsg({ tone: "success", text: action === "approve" ? T.approved : T.rejected });
      list.reload();
    } catch (e) {
      setMsg({ tone: "error", text: errorText(e) });
    } finally {
      setBusyId("");
    }
  }

  const chips = [
    { id: "pending", label: T.viewPending },
    { id: "all", label: T.viewAll },
  ];

  return (
    <PageContainer>
      <PageHero icon={IconHourglass} title={T.title} />
      {msg && (
        <Alert tone={msg.tone} className="mb-4" onDismiss={() => setMsg(null)}>
          {msg.text}
        </Alert>
      )}
      <div className="mb-3">
        <Chips items={chips} value={view} onChange={(v) => setView(v as View)} wrap />
      </div>
      {list.error && !fresh ? (
        <section className="surface">
          <ReloadState onRetry={list.reload} label={T.loadError} />
        </section>
      ) : !fresh ? (
        <LoadingState />
      ) : rows.length === 0 ? (
        <AdminEmpty icon={view === "pending" ? IconSuccess : IconStatus} title={view === "pending" ? T.emptyPending : T.emptyAll} />
      ) : (
        <ul className="grid grid-cols-1 gap-3 lg:grid-cols-2">
          {rows.map((r) => (
            <li key={r.id} className="surface flex flex-col gap-3 p-4">
              <div className="flex items-start gap-3">
                <span className="min-w-0 flex-1">
                  <span className="flex flex-wrap items-center gap-1.5">
                    <Badge variant={variantOf(r.status)}>{T.status[r.status]}</Badge>
                    <Badge variant={r.on_shift ? "success" : "neutral"}>{r.on_shift ? T.onShift : T.offShift}</Badge>
                  </span>
                  <span className="mt-1 block truncate font-bold">{r.driver_name || r.driver_phone}</span>
                  {r.driver_phone && (
                    <a dir="ltr" className="inline-flex items-center gap-1 text-sm underline" href={`tel:${r.driver_phone}`}>
                      <IconPhone size={13} />
                      {r.driver_phone}
                    </a>
                  )}
                </span>
                <span className="shrink-0 text-end">
                  <span className="figure block">{T.since.replace("{t}", fmtSince(r.created_at))}</span>
                  <span className="block text-xs text-ink-muted" dir="ltr">
                    {fmtDateTime(r.created_at)}
                  </span>
                </span>
              </div>

              <p className="border-s-2 border-line ps-2 text-sm">
                <span className="block text-xs text-ink-muted">{T.reasonLabel}</span>
                {r.reason}
              </p>

              {r.status === "pending" ? (
                <>
                  {r.active_orders > 0 && (
                    <Alert tone="warning">
                      <span className="font-bold">{T.activeOrders.replace("{n}", fmtNum(r.active_orders))}</span>
                      {" — "}
                      {T.openOrderWarn}
                    </Alert>
                  )}
                  {canManage && (
                    <>
                      <Textarea
                        label={T.note}
                        placeholder={T.notePlaceholder}
                        rows={2}
                        value={notes[r.id] ?? ""}
                        disabled={busyId === r.id}
                        onChange={(e) => setNotes((n) => ({ ...n, [r.id]: e.target.value }))}
                      />
                      <div className="mt-auto grid grid-cols-1 gap-2 border-t border-line-soft pt-3 sm:grid-cols-2">
                        <Button className="w-full" disabled={!!busyId} onClick={() => void decide(r, "approve")}>
                          {T.approve}
                        </Button>
                        <Button
                          variant="danger"
                          className="w-full"
                          disabled={!!busyId}
                          onClick={() => void decide(r, "reject")}
                        >
                          {T.reject}
                        </Button>
                      </div>
                    </>
                  )}
                </>
              ) : (
                <div className="space-y-0.5 rounded-control bg-field px-3 py-2 text-sm">
                  {r.note && <p>{r.note}</p>}
                  {(r.decided_by || r.decided_at) && (
                    <p className="text-xs text-ink-muted">
                      {T.decidedBy
                        .replace("{name}", r.decided_by || "—")
                        .replace("{t}", r.decided_at ? fmtDateTime(r.decided_at) : "")}
                    </p>
                  )}
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
    </PageContainer>
  );
}
