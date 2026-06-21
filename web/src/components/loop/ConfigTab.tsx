import { useEffect, useState } from 'react';
import { api } from '../../api/rest';
import type { ProjectProfile } from '../../api/rest';
import { fmtCost, fmtNum, formatHookCommand, isHookActive, maskWebhook } from './ConfigTab.utils';

/* ── Component ─────────────────────────────────────────────────── */

export function ConfigTab({
  projectDir,
  currentCost,
}: {
  projectDir?: string;
  currentCost?: number;
  currentTokensIn?: number;
  currentTokensOut?: number;
}) {
  const [profile, setProfile] = useState<ProjectProfile | null>(null);
  const [fetching, setFetching] = useState(true);
  const [fetchError, setFetchError] = useState<string | null>(null);

  // Reset the fetch state when projectDir changes by adjusting state during
  // render (storing the previous projectDir) instead of mirroring it into
  // state from an effect. This keeps the effect free of synchronous setState
  // calls that would trigger cascading renders.
  // https://react.dev/reference/react/useState#storing-information-from-previous-renders
  const [prevProjectDir, setPrevProjectDir] = useState(projectDir);
  if (prevProjectDir !== projectDir) {
    setPrevProjectDir(projectDir);
    setProfile(null);
    setFetching(true);
    setFetchError(null);
  }

  useEffect(() => {
    if (!projectDir) return;
    api
      .getProjectProfile(projectDir)
      .then(setProfile)
      .catch(() => setFetchError('Could not load profile'))
      .finally(() => setFetching(false));
  }, [projectDir]);

  const loading = projectDir ? fetching : false;
  const error = projectDir ? fetchError : 'No project directory';

  if (loading) {
    return (
      <div className="flex-1 animate-entrance-fade flex items-center justify-center min-h-[200px]">
        <div className="w-5 h-5 border border-primary/30 border-t-primary rounded-full animate-spin" />
      </div>
    );
  }

  if (error || !profile) {
    return (
      <div className="flex-1 animate-entrance flex items-center justify-center min-h-[200px]">
        <div className="text-center">
          <p className="text-[0.6875rem] font-mono text-on-surface-variant uppercase tracking-widest mb-2">
            {error ?? 'No profile'}
          </p>
          <code className="text-[0.75rem] font-mono text-on-surface-variant/50 bg-surface-container-high px-2 py-1 rounded-sm">
            yara --init
          </code>
        </div>
      </div>
    );
  }

  /* ── Extract data ────────────────────────────────────────────── */
  const engine = profile.engine || 'claude';
  const model = profile.model;
  const lang = profile.project?.language;
  const framework = profile.project?.framework;
  const projectName = profile.project?.name;
  const timeout = profile.idleTimeout;
  const limits = profile.costLimits;
  const rules = profile.rules ?? [];
  const boundaries = profile.boundaries ?? [];
  const hitl = profile.hitl;

  const hasLimits = limits && (limits.maxCostPerSession != null || limits.maxCostPerTask != null);
  const budgetPct =
    hasLimits && limits!.maxCostPerSession != null && currentCost != null && currentCost > 0
      ? Math.min((currentCost / limits!.maxCostPerSession) * 100, 100)
      : null;
  const budgetOver = budgetPct != null && budgetPct >= 90;

  const integrations = [
    { name: 'Discord', url: profile.notifications?.discord_webhook },
    { name: 'Slack', url: profile.notifications?.slack_webhook },
    { name: 'Webhook', url: profile.notifications?.custom_webhook },
  ];
  const connectedCount = integrations.filter((i) => i.url).length;

  const hookEntries = [
    { key: 'pre_loop' as const, label: 'Pre-loop' },
    { key: 'pre_task' as const, label: 'Pre-task' },
    { key: 'post_task' as const, label: 'Post-task' },
    { key: 'on_merge' as const, label: 'On merge' },
    { key: 'post_loop' as const, label: 'Post-loop' },
    { key: 'on_failure' as const, label: 'On failure' },
  ];
  const activeHookCount = hookEntries.filter((h) => isHookActive(profile.hooks?.[h.key])).length;

  return (
    <div className="flex-1 animate-entrance flex flex-col gap-5">
      {/* ══ Identity Strip ════════════════════════════════════════ */}
      <div className="flex items-baseline gap-3 flex-wrap pb-4 border-b border-outline-variant/10">
        <span className="text-2xl font-light text-on-surface tracking-tight">{engine}</span>
        {model && (
          <span className="text-[0.8125rem] font-mono text-on-surface-variant/50">{model}</span>
        )}
        <div className="flex items-center gap-2 ml-auto text-[0.6875rem] font-mono text-on-surface-variant/40">
          {[projectName, lang, framework].filter(Boolean).map((v, i) => (
            <span key={i}>{v}</span>
          ))}
          {timeout && <span>{timeout}s</span>}
        </div>
      </div>

      {/* ══ Panel Grid ════════════════════════════════════════════
          Each panel is a self-contained ghost-bordered unit.
          Clear visual separation. Scannable at a glance.      */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        {/* ── Limits ──────────────────────────────────────────── */}
        <Panel>
          <PanelHead label="Limits" />
          <div className="px-4 pb-3">
            {hasLimits ? (
              <>
                <div className="space-y-0.5 text-[0.6875rem] font-mono">
                  {limits!.maxCostPerSession != null && (
                    <Row label="Session" value={fmtCost(limits!.maxCostPerSession)} />
                  )}
                  {limits!.maxCostPerTask != null && (
                    <Row label="Per task" value={fmtCost(limits!.maxCostPerTask)} />
                  )}
                  {limits!.maxTokensIn != null && (
                    <Row label="Input tokens" value={fmtNum(limits!.maxTokensIn)} />
                  )}
                  {limits!.maxTokensOut != null && (
                    <Row label="Output tokens" value={fmtNum(limits!.maxTokensOut)} />
                  )}
                </div>
                {/* Budget bar — prominent when active */}
                {budgetPct != null && (
                  <div className="mt-2.5 pt-2.5 border-t border-outline-variant/10">
                    <div className="flex items-center justify-between mb-1.5">
                      <span className="text-[0.5625rem] font-mono text-on-surface-variant/40 uppercase tracking-wider">
                        Budget used
                      </span>
                      <span
                        className={`text-[0.625rem] font-mono tabular-nums ${budgetOver ? 'text-warning' : 'text-on-surface-variant/50'}`}
                      >
                        {fmtCost(currentCost ?? 0)} / {fmtCost(limits!.maxCostPerSession!)}
                      </span>
                    </div>
                    <div className="h-1.5 bg-surface-container-high rounded-sm overflow-hidden">
                      <div
                        className="h-full rounded-sm transition-all duration-500"
                        style={{
                          width: `${budgetPct}%`,
                          backgroundColor: budgetOver ? 'var(--t-warning)' : 'var(--t-primary)',
                          opacity: budgetOver ? 0.7 : 0.4,
                        }}
                      />
                    </div>
                    <span
                      className={`text-[0.625rem] font-mono tabular-nums mt-1 block ${budgetOver ? 'text-warning' : 'text-on-surface-variant/35'}`}
                    >
                      {budgetPct.toFixed(0)}%
                    </span>
                  </div>
                )}
              </>
            ) : (
              <Dim>No limits set</Dim>
            )}
          </div>
        </Panel>

        {/* ── Connections ─────────────────────────────────────── */}
        <Panel>
          <PanelHead
            label="Connections"
            right={connectedCount > 0 ? `${connectedCount}` : undefined}
          />
          <div className="px-4 pb-3">
            <div className="space-y-1.5">
              {integrations.map(({ name, url }) => (
                <div key={name} className="flex items-center gap-2 text-[0.6875rem] font-mono">
                  <span
                    className={`w-1.5 h-1.5 rounded-full shrink-0 transition-colors ${url ? 'bg-success/60' : 'bg-outline-variant/20'}`}
                  />
                  <span className={url ? 'text-on-surface/80' : 'text-on-surface-variant/30'}>
                    {name}
                  </span>
                  {url && (
                    <span
                      className="text-[0.625rem] text-on-surface-variant/35 ml-auto truncate"
                      title={url}
                    >
                      {maskWebhook(url)}
                    </span>
                  )}
                </div>
              ))}
            </div>
            {connectedCount === 0 && <Dim className="mt-2">No integrations</Dim>}
          </div>
        </Panel>

        {/* ── HITL ────────────────────────────────────────────── */}
        <Panel>
          <PanelHead label="HITL" />
          <div className="px-4 pb-3">
            {hitl && hitl.enabled ? (
              <div className="space-y-0.5 text-[0.6875rem] font-mono">
                <Row label="Status" value="Active" accent="text-success/70" />
                {hitl.default_timeout > 0 && (
                  <Row label="Timeout" value={`${hitl.default_timeout}s`} />
                )}
                {hitl.checkin_interval > 0 && (
                  <Row label="Check-in" value={`${hitl.checkin_interval}m`} />
                )}
                <Row label="Questions" value={hitl.agent_questions ? 'Yes' : 'No'} />
                {(hitl.approval_gates?.length ?? 0) > 0 && (
                  <div className="mt-2 pt-2 border-t border-outline-variant/10 space-y-0.5">
                    <span className="text-[0.5625rem] font-mono text-on-surface-variant/35 uppercase tracking-wider">
                      Gates
                    </span>
                    {hitl.approval_gates!.map((g, i) => (
                      <div key={i} className="text-[0.625rem] text-on-surface-variant/50">
                        {g.name} <span className="text-on-surface-variant/25">→</span> {g.trigger}
                      </div>
                    ))}
                  </div>
                )}
                {(hitl.escalation_chain?.length ?? 0) > 0 && (
                  <div className="mt-2 pt-2 border-t border-outline-variant/10 space-y-0.5">
                    <span className="text-[0.5625rem] font-mono text-on-surface-variant/35 uppercase tracking-wider">
                      Escalation
                    </span>
                    {hitl.escalation_chain!.map((s, i) => (
                      <div key={i} className="text-[0.625rem] text-on-surface-variant/50">
                        {s.channel} <span className="text-on-surface-variant/25">@</span>{' '}
                        {s.delay_minutes}m
                      </div>
                    ))}
                  </div>
                )}
              </div>
            ) : (
              <Dim>Disabled</Dim>
            )}
          </div>
        </Panel>

        {/* ── Hooks ───────────────────────────────────────────── */}
        <Panel>
          <PanelHead
            label="Hooks"
            right={activeHookCount > 0 ? `${activeHookCount}/6` : undefined}
          />
          <div className="px-4 pb-3">
            {activeHookCount > 0 ? (
              <div className="space-y-1">
                {hookEntries.map(({ key, label }) => {
                  const cmd = profile.hooks?.[key];
                  const active = isHookActive(cmd);
                  return (
                    <div key={key} className="flex items-center gap-2 text-[0.6875rem] font-mono">
                      <span
                        className={`w-1.5 h-1.5 rounded-full shrink-0 ${active ? 'bg-primary/50' : 'bg-outline-variant/20'}`}
                      />
                      <span
                        className={active ? 'text-on-surface/70' : 'text-on-surface-variant/30'}
                      >
                        {label}
                      </span>
                      {active && (
                        <span
                          className="text-[0.5625rem] text-on-surface-variant/30 ml-auto truncate font-mono"
                          title={Array.isArray(cmd) ? cmd.join('; ') : cmd}
                        >
                          {formatHookCommand(cmd)}
                        </span>
                      )}
                    </div>
                  );
                })}
              </div>
            ) : (
              <Dim>No hooks</Dim>
            )}
          </div>
        </Panel>
      </div>

      {/* ══ Rules & Boundaries ═══════════════════════════════════
          These are directive text — different from key-value panels.
          Two columns when both exist, single column otherwise.
          Each in its own bordered container for separation.     */}
      {(rules.length > 0 || boundaries.length > 0) && (
        <div
          className={`grid gap-4 ${rules.length > 0 && boundaries.length > 0 ? 'grid-cols-1 lg:grid-cols-2' : 'grid-cols-1'}`}
        >
          {rules.length > 0 && (
            <Panel>
              <PanelHead label="Rules" right={`${rules.length}`} />
              <div className="px-4 pb-3 space-y-1">
                {rules.map((rule, i) => (
                  <div
                    key={i}
                    className="text-[0.75rem] text-on-surface-variant/60 leading-relaxed py-0.5"
                  >
                    {rule}
                  </div>
                ))}
              </div>
            </Panel>
          )}
          {boundaries.length > 0 && (
            <Panel>
              <PanelHead label="Boundaries" right={`${boundaries.length}`} />
              <div className="px-4 pb-3 space-y-1">
                {boundaries.map((b, i) => (
                  <div
                    key={i}
                    className="text-[0.75rem] text-on-surface-variant/60 leading-relaxed py-0.5"
                  >
                    {b}
                  </div>
                ))}
              </div>
            </Panel>
          )}
        </div>
      )}

      {/* ══ Description ══════════════════════════════════════════ */}
      {profile.project?.description && (
        <div className="pt-3 border-t border-outline-variant/10">
          <p className="text-[0.8125rem] text-on-surface-variant/50 leading-relaxed max-w-2xl">
            {profile.project.description}
          </p>
        </div>
      )}
    </div>
  );
}

/* ── Primitives ──────────────────────────────────────────────── */

function Panel({ children }: { children: React.ReactNode }) {
  return (
    <div className="ghost-border rounded-sm bg-surface-container-lowest/50 flex flex-col">
      {children}
    </div>
  );
}

function PanelHead({ label, right }: { label: string; right?: string }) {
  return (
    <div className="flex items-baseline justify-between px-4 pt-3 pb-1.5 border-b border-outline-variant/10">
      <span className="text-[0.625rem] font-mono uppercase tracking-[0.12em] text-on-surface-variant/60">
        {label}
      </span>
      {right && (
        <span className="text-[0.5625rem] font-mono text-on-surface-variant/30 tabular-nums">
          {right}
        </span>
      )}
    </div>
  );
}

function Row({ label, value, accent }: { label: string; value: string; accent?: string }) {
  return (
    <div className="flex items-baseline justify-between py-0.5">
      <span className="text-on-surface-variant/40">{label}</span>
      <span className={`tabular-nums ${accent ?? 'text-on-surface-variant/70'}`}>{value}</span>
    </div>
  );
}

function Dim({ children, className }: { children: string; className?: string }) {
  return (
    <span className={`text-[0.6875rem] font-mono text-on-surface-variant/25 ${className ?? ''}`}>
      {children}
    </span>
  );
}
