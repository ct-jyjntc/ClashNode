import { memo, useMemo, useState } from "react";
import { Download, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { PageHeader } from "@/shared/components/page-header";
import {
  ListPage,
  ListPanel,
} from "@/shared/components/list-panel";
import { useAppStore, type NormalizedLog } from "@/shared/hooks/use-app-state";
import { getApi } from "@/shared/lib/api";
import { useI18n } from "@/shared/i18n";

const HEAD_ROW =
  "grid h-9 w-full min-w-0 shrink-0 grid-cols-[7.5rem_4.5rem_minmax(0,1fr)] items-center gap-2 border-b border-border/60 px-3 text-xs font-normal text-muted-foreground";
const BODY_ROW =
  "grid h-9 w-full min-w-0 grid-cols-[7.5rem_4.5rem_minmax(0,1fr)] items-center gap-2 border-b border-border/40 px-3 text-left text-xs transition-colors hover:bg-secondary/40";

const LogRow = memo(function LogRow({ line }: { line: NormalizedLog }) {
  return (
    <div className={BODY_ROW}>
      <span className="truncate tabular-nums text-muted-foreground">
        {line.time}
      </span>
      <Badge
        variant="secondary"
        className="w-full max-w-[4.5rem] justify-center truncate px-1"
      >
        {line.type}
      </Badge>
      <span className="min-w-0 truncate" title={line.message}>
        {line.message}
      </span>
    </div>
  );
});

export function LogsPage() {
  const { t } = useI18n();
  const logs = useAppStore((s) => s.logs);
  const clearLogs = useAppStore((s) => s.clearLogs);
  const [q, setQ] = useState("");
  const [exporting, setExporting] = useState(false);

  const filtered = useMemo(() => {
    const needle = q.trim().toLowerCase();
    if (!needle) return logs;
    return logs.filter(
      (l) =>
        l.message.toLowerCase().includes(needle) ||
        l.type.toLowerCase().includes(needle) ||
        l.time.toLowerCase().includes(needle) ||
        l.raw.toLowerCase().includes(needle),
    );
  }, [logs, q]);

  async function exportLogs() {
    setExporting(true);
    try {
      const content = filtered
        .map((l) => `${l.time}\t${l.type}\t${l.message}`)
        .join("\n");
      const path = await getApi().saveText(
        content,
        `clashnode-logs-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-")}.txt`,
      );
      if (path) toast.success(`${t.logs.exported}: ${path}`);
    } catch (e) {
      toast.error(e instanceof Error ? e.message : String(e));
    } finally {
      setExporting(false);
    }
  }

  return (
    <ListPage className="min-w-0 overflow-hidden">
      <PageHeader
        title={t.logs.title}
        description={t.logs.description}
        actions={
          <div className="flex shrink-0 items-center gap-2">
            <Button
              size="sm"
              variant="outline"
              disabled={!filtered.length || exporting}
              onClick={() => void exportLogs()}
            >
              <Download className="mr-1 size-3.5" />
              {t.logs.export}
            </Button>
            <Button size="sm" variant="outline" onClick={() => clearLogs()}>
              <Trash2 className="mr-1 size-3.5" />
              {t.common.clear}
            </Button>
          </div>
        }
      />
      <Input
        value={q}
        onChange={(e) => setQ(e.target.value)}
        placeholder={t.logs.filter}
        className="h-8 max-w-sm shrink-0 text-xs"
      />
      <ListPanel
        className="min-w-0 overflow-hidden"
        isEmpty={!filtered.length}
        empty={t.logs.empty}
        header={
          <div className={HEAD_ROW}>
            <span className="truncate">{t.logs.time}</span>
            <span className="truncate">{t.logs.level}</span>
            <span className="min-w-0 truncate">{t.logs.message}</span>
          </div>
        }
      >
        <div className="min-w-0 font-mono">
          {filtered.map((line, index) => (
            <LogRow
              key={`${index}-${line.time}-${line.message.slice(0, 24)}`}
              line={line}
            />
          ))}
        </div>
      </ListPanel>
    </ListPage>
  );
}
