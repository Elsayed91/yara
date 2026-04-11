import { useEffect, useState } from 'react';
import { api } from '../../api/rest';
import type { ProjectProfile } from '../../api/rest';

function Row({ label, value, mono = true }: { label: string; value?: string | number | null; mono?: boolean }) {
  if (value == null || value === '') return null;
  return (
    <div className="flex justify-between items-start gap-3 text-xs">
      <span className="text-on-surface-variant/50 font-mono shrink-0">{label}</span>
      <span className={`text-on-surface text-right truncate max-w-[220px] ${mono ? 'font-mono' : ''}`} title={String(value)}>{value}</span>
    </div>
  );
}

function Section({ title, children, icon }: { title: string; children: React.ReactNode; icon?: string }) {
  return (
    <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg px-5 py-4">
      <div className="flex items-center gap-2 mb-3">
        {icon && <span className="material-symbols-outlined text-sm text-on-surface-variant/30" aria-hidden="true">{icon}</span>}
        <span className="text-[10px] font-mono text-on-surface-variant/50 uppercase tracking-widest">{title}</span>
      </div>
      {children}
    </div>
  );
}

function TagList({ items }: { items: string[] }) {
  if (items.length === 0) return <span className="text-xs font-mono text-on-surface-variant/30">None configured</span>;
  return (
    <div className="flex flex-wrap gap-1.5">
      {items.map((item, i) => (
        <span
          key={i}
          className="inline-block px-2 py-0.5 text-[10px] font-mono text-on-surface-variant/70 bg-surface-container-high border border-outline-variant/10 rounded"
          title={item}
        >
          {item.length > 60 ? item.slice(0, 57) + '...' : item}
        </span>
      ))}
    </div>
  );
}

function maskWebhook(url?: string): string {
  if (!url) return '';
  try {
    const u = new URL(url);
    const path = u.pathname;
    return `${u.host}${path.length > 20 ? path.slice(0, 17) + '...' : path}`;
  } catch {
    return url.length > 30 ? url.slice(0, 27) + '...' : url;
  }
}

function BudgetGauge({ label, current, limit }: { label: string; current: number; limit: number }) {
  const fraction = limit > 0 ? Math.min(current / limit, 1) : 0;
  const pct = Math.round(fraction * 100);
  const isOver = fraction >= 0.9;
  return (
    <div className="mt-3">
      <div className="flex justify-between text-[10px] font-mono mb-1">
        <span className="text-on-surface-variant/50">{label}</span>
        <span className={isOver ? 'text-warning' : 'text-on-surface-variant/50'}>{pct}%</span>
      </div>
      <div className="h-1.5 bg-surface-container-high rounded-full overflow-hidden">
        <div
          className={`h-full rounded-full transition-all duration-500 ${isOver ? 'bg-warning' : 'bg-primary/50'}`}
          style={{ width: `${pct}%` }}
        />
      </div>
      <div className="flex justify-between text-[10px] font-mono mt-1 text-on-surface-variant/30">
        <span>current</span>
        <span>limit</span>
      </div>
    </div>
  );
}

export function ConfigTab({
  projectDir,
  currentCost,
  currentTokensIn,
  currentTokensOut,
}: {
  projectDir?: string;
  currentCost?: number;
  currentTokensIn?: number;
  currentTokensOut?: number;
}) {
  const [profile, setProfile] = useState<ProjectProfile | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!projectDir) {
      setLoading(false);
      setError('No project directory');
      return;
    }
    setLoading(true);
    setError(null);
    api.getProjectProfile(projectDir)
      .then(setProfile)
      .catch(() => setError('Could not load profile'))
      .finally(() => setLoading(false));
  }, [projectDir]);

  if (loading) {
    return (
      <div className="flex-1 animate-entrance-fade">
        <div className="flex flex-col items-center justify-center min-h-[200px]">
          <div className="skeleton h-5 w-32 mb-4" />
          <div className="skeleton h-3 w-48" />
        </div>
      </div>
    );
  }

  if (error || !profile) {
    return (
      <div className="flex-1 animate-entrance">
        <div className="bg-surface-container-lowest border border-outline-variant/15 rounded-lg p-12 text-center">
          <span className="material-symbols-outlined text-3xl text-on-surface-variant/15 mb-3 block" aria-hidden="true">settings</span>
          <div className="text-on-surface-variant/50 font-mono text-xs uppercase tracking-widest">
            {error ?? 'No profile available'}
          </div>
          <p className="text-on-surface-variant/50 text-xs mt-2">
            Run <code className="text-[10px] bg-surface-container-high px-1.5 py-0.5 rounded font-mono">yara --init</code> to create a project profile
          </p>
        </div>
      </div>
    );
  }

  const hasNotifications = !!(profile.notifications?.discord_webhook || profile.notifications?.slack_webhook || profile.notifications?.custom_webhook);
  const hasHooks = profile.hooks && Object.values(profile.hooks).some(Boolean);
  const hasCostLimits = profile.costLimits && (
    profile.costLimits.maxCostPerTask != null ||
    profile.costLimits.maxCostPerSession != null ||
    profile.costLimits.maxTokensIn != null ||
    profile.costLimits.maxTokensOut != null
  );

  return (
    <div className="flex-1 animate-entrance">
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
        {/* ── Left column ──────────────────────────────────────────── */}
        <div className="lg:col-span-8 space-y-4">

          {/* Engine & Execution */}
          <Section title="Engine & Execution" icon="memory">
            <div className="space-y-2.5">
              <Row label="Engine" value={profile.engine || 'default'} />
              <Row label="Model" value={profile.model} />
              <Row label="Idle Timeout" value={profile.idleTimeout ? `${profile.idleTimeout}s` : undefined} />
              {profile.project?.name && <Row label="Project" value={profile.project.name} />}
              {profile.project?.language && <Row label="Language" value={profile.project.language} />}
              {profile.project?.framework && <Row label="Framework" value={profile.project.framework} />}
            </div>
          </Section>

          {/* Cost Limits */}
          <Section title="Cost Limits" icon="savings">
            {hasCostLimits ? (
              <div>
                <div className="space-y-2.5">
                  {profile.costLimits!.maxCostPerSession != null && (
                    <Row label="Max Cost / Session" value={`$${profile.costLimits!.maxCostPerSession}`} />
                  )}
                  {profile.costLimits!.maxCostPerTask != null && (
                    <Row label="Max Cost / Task" value={`$${profile.costLimits!.maxCostPerTask}`} />
                  )}
                  {profile.costLimits!.maxTokensIn != null && (
                    <Row label="Max Tokens In" value={profile.costLimits!.maxTokensIn.toLocaleString()} />
                  )}
                  {profile.costLimits!.maxTokensOut != null && (
                    <Row label="Max Tokens Out" value={profile.costLimits!.maxTokensOut.toLocaleString()} />
                  )}
                  {profile.costLimits!.onLimit && (
                    <Row label="On Limit" value={profile.costLimits!.onLimit} />
                  )}
                </div>
                {/* Budget gauges if we have current usage data */}
                {profile.costLimits!.maxCostPerSession != null && currentCost != null && currentCost > 0 && (
                  <BudgetGauge label="Session Budget" current={currentCost} limit={profile.costLimits!.maxCostPerSession} />
                )}
                {profile.costLimits!.maxTokensIn != null && currentTokensIn != null && currentTokensIn > 0 && (
                  <BudgetGauge label="Input Token Budget" current={currentTokensIn} limit={profile.costLimits!.maxTokensIn} />
                )}
                {profile.costLimits!.maxTokensOut != null && currentTokensOut != null && currentTokensOut > 0 && (
                  <BudgetGauge label="Output Token Budget" current={currentTokensOut} limit={profile.costLimits!.maxTokensOut} />
                )}
              </div>
            ) : (
              <span className="text-xs font-mono text-on-surface-variant/30">No cost limits configured</span>
            )}
          </Section>

          {/* Rules */}
          {(profile.rules?.length ?? 0) > 0 && (
            <Section title="Rules" icon="rule">
              <TagList items={profile.rules} />
            </Section>
          )}

          {/* Boundaries */}
          {(profile.boundaries?.length ?? 0) > 0 && (
            <Section title="Boundaries" icon="block">
              <TagList items={profile.boundaries} />
            </Section>
          )}
        </div>

        {/* ── Right column ─────────────────────────────────────────── */}
        <div className="lg:col-span-4 space-y-4">

          {/* Human-in-the-Loop */}
          <Section title="Human-in-the-Loop" icon="person">
            {profile.hitl ? (
              <div className="space-y-2.5">
                <Row label="Enabled" value={profile.hitl.enabled ? 'Yes' : 'No'} />
                {profile.hitl.enabled && (
                  <>
                    {profile.hitl.default_timeout > 0 && (
                      <Row label="Default Timeout" value={`${profile.hitl.default_timeout}s`} />
                    )}
                    {profile.hitl.checkin_interval > 0 && (
                      <Row label="Check-in Interval" value={`${profile.hitl.checkin_interval}m`} />
                    )}
                    <Row label="Agent Questions" value={profile.hitl.agent_questions ? 'Yes' : 'No'} />
                    {(profile.hitl.approval_gates?.length ?? 0) > 0 && (
                      <div>
                        <span className="text-[10px] font-mono text-on-surface-variant/40 block mb-1.5">Approval Gates</span>
                        <div className="space-y-1">
                          {profile.hitl.approval_gates!.map((gate, i) => (
                            <div key={i} className="text-[10px] font-mono text-on-surface-variant/60 bg-surface-container-high px-2 py-1 rounded">
                              {gate.name} <span className="text-on-surface-variant/30">on</span> {gate.trigger}
                            </div>
                          ))}
                        </div>
                      </div>
                    )}
                    {(profile.hitl.escalation_chain?.length ?? 0) > 0 && (
                      <div>
                        <span className="text-[10px] font-mono text-on-surface-variant/40 block mb-1.5">Escalation Chain</span>
                        <div className="space-y-1">
                          {profile.hitl.escalation_chain!.map((step, i) => (
                            <div key={i} className="text-[10px] font-mono text-on-surface-variant/60 bg-surface-container-high px-2 py-1 rounded">
                              {step.channel} <span className="text-on-surface-variant/30">after</span> {step.delay_minutes}m
                            </div>
                          ))}
                        </div>
                      </div>
                    )}
                  </>
                )}
              </div>
            ) : (
              <span className="text-xs font-mono text-on-surface-variant/30">Not configured</span>
            )}
          </Section>

          {/* Notifications */}
          <Section title="Notifications" icon="notifications">
            {hasNotifications ? (
              <div className="space-y-2.5">
                {profile.notifications.discord_webhook && (
                  <div className="flex items-center gap-2 text-xs">
                    <span className="w-1.5 h-1.5 rounded-full bg-success shrink-0" />
                    <span className="text-on-surface-variant/50 font-mono shrink-0">Discord</span>
                    <span className="text-on-surface-variant/40 font-mono text-[10px] truncate">{maskWebhook(profile.notifications.discord_webhook)}</span>
                  </div>
                )}
                {profile.notifications.slack_webhook && (
                  <div className="flex items-center gap-2 text-xs">
                    <span className="w-1.5 h-1.5 rounded-full bg-success shrink-0" />
                    <span className="text-on-surface-variant/50 font-mono shrink-0">Slack</span>
                    <span className="text-on-surface-variant/40 font-mono text-[10px] truncate">{maskWebhook(profile.notifications.slack_webhook)}</span>
                  </div>
                )}
                {profile.notifications.custom_webhook && (
                  <div className="flex items-center gap-2 text-xs">
                    <span className="w-1.5 h-1.5 rounded-full bg-success shrink-0" />
                    <span className="text-on-surface-variant/50 font-mono shrink-0">Custom</span>
                    <span className="text-on-surface-variant/40 font-mono text-[10px] truncate">{maskWebhook(profile.notifications.custom_webhook)}</span>
                  </div>
                )}
              </div>
            ) : (
              <span className="text-xs font-mono text-on-surface-variant/30">No webhooks configured</span>
            )}
          </Section>

          {/* Hooks */}
          <Section title="Hooks" icon="webhook">
            {hasHooks ? (
              <div className="space-y-2.5">
                {profile.hooks!.pre_loop && <Row label="Pre-Loop" value={profile.hooks!.pre_loop} />}
                {profile.hooks!.pre_task && <Row label="Pre-Task" value={profile.hooks!.pre_task} />}
                {profile.hooks!.post_task && <Row label="Post-Task" value={profile.hooks!.post_task} />}
                {profile.hooks!.on_merge && <Row label="On Merge" value={profile.hooks!.on_merge} />}
                {profile.hooks!.post_loop && <Row label="Post-Loop" value={profile.hooks!.post_loop} />}
                {profile.hooks!.on_failure && <Row label="On Failure" value={profile.hooks!.on_failure} />}
              </div>
            ) : (
              <span className="text-xs font-mono text-on-surface-variant/30">No hooks configured</span>
            )}
          </Section>

          {/* Project Description */}
          {profile.project?.description && (
            <Section title="Description" icon="info">
              <p className="text-xs text-on-surface-variant/60 leading-relaxed">{profile.project.description}</p>
            </Section>
          )}
        </div>
      </div>
    </div>
  );
}
