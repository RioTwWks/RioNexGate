import { useCallback, useEffect, useState } from 'react';
import {
  getStealthSettings,
  testDestAvailability,
  updateStealthSettings,
} from '../services/api';
import { StealthWarnings } from '../components/StealthWarnings';
import { PageHeader, Spinner } from '../components/ui';
import type { AWGPreset, DestTestResult, Hysteria2Preset, StealthSettings } from '../types/stealth';
import { FINGERPRINT_OPTIONS } from '../types/stealth';

const DEFAULT_SETTINGS: StealthSettings = {
  presets: {
    xhttp_reality: { enabled: true, port: 443 },
    vision_reality: { enabled: true, port: 8443 },
    tls: { enabled: false, port: 2053 },
    amneziawg: { enabled: false, port: 51820, jc: 4, jmin: 40, jmax: 70, s1: 84, s2: 0 },
    hysteria2: { enabled: false, port: 443, obfs_password: '' },
  },
  reality: {
    dest: '',
    server_names: [],
    fingerprint: 'firefox',
    short_ids: [],
  },
  fragmentation: {
    enabled: false,
    strategy: 'serverhello',
    length: '50-100',
    delay: '10-20',
    max_split: '2-4',
  },
};

type SimplePresetKey = 'xhttp_reality' | 'vision_reality' | 'tls';

const SIMPLE_PRESETS: Record<SimplePresetKey, string> = {
  xhttp_reality: 'VLESS + Reality + XHTTP (primary)',
  vision_reality: 'VLESS + Reality + Vision (fallback)',
  tls: 'VLESS + TLS (mobile)',
};

export function Stealth() {
  const [settings, setSettings] = useState<StealthSettings>(DEFAULT_SETTINGS);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const [testResult, setTestResult] = useState<DestTestResult | null>(null);
  const [testing, setTesting] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const data = await getStealthSettings();
      setSettings(data);
    } catch {
      setError('Failed to load stealth settings. Using defaults until backend is ready.');
      setSettings(DEFAULT_SETTINGS);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const save = async () => {
    setSaving(true);
    setMessage('');
    setError('');
    try {
      const updated = await updateStealthSettings(settings);
      setSettings(updated);
      setMessage('Settings saved. Core reload may be required.');
    } catch {
      setError('Failed to save settings. Backend endpoint may not be ready yet.');
    } finally {
      setSaving(false);
    }
  };

  const testDest = async () => {
    if (!settings.reality.dest) return;
    setTesting(true);
    setTestResult(null);
    try {
      const result = await testDestAvailability(settings.reality.dest);
      setTestResult(result);
    } catch {
      setTestResult({
        reachable: false,
        error: 'Test request failed. Backend endpoint may not be ready yet.',
      });
    } finally {
      setTesting(false);
    }
  };

  const updatePreset = (
    key: SimplePresetKey,
    field: 'enabled' | 'port',
    value: boolean | number,
  ) => {
    setSettings((prev) => ({
      ...prev,
      presets: {
        ...prev.presets,
        [key]: { ...prev.presets[key], [field]: value },
      },
    }));
  };

  const updateAWG = (field: keyof AWGPreset, value: boolean | number) => {
    setSettings((prev) => ({
      ...prev,
      presets: {
        ...prev.presets,
        amneziawg: { ...prev.presets.amneziawg, [field]: value },
      },
    }));
  };

  const updateHysteria2 = (field: keyof Hysteria2Preset, value: boolean | number | string) => {
    setSettings((prev) => ({
      ...prev,
      presets: {
        ...prev.presets,
        hysteria2: { ...prev.presets.hysteria2, [field]: value },
      },
    }));
  };

  const updateReality = (field: keyof StealthSettings['reality'], value: string | string[]) => {
    setSettings((prev) => ({
      ...prev,
      reality: { ...prev.reality, [field]: value },
    }));
  };

  if (loading) {
    return (
      <div className="page">
        <PageHeader title="Transports / Stealth" />
        <Spinner />
      </div>
    );
  }

  return (
    <div className="page max-w-3xl">
      <PageHeader
        title="Transports / Stealth"
        subtitle="Configure anti-DPI transport presets, Reality masking, and fingerprint defaults."
        actions={
          <button type="button" onClick={save} disabled={saving} className="btn-primary">
            {saving ? 'Saving…' : 'Save settings'}
          </button>
        }
      />

      {message && <p className="alert-ok">{message}</p>}
      {error && <p className="alert-warn">{error}</p>}

      <StealthWarnings settings={settings} />

      <section className="card-pad space-y-4">
        <h2 className="text-lg font-medium">Transport presets</h2>
        {(Object.keys(SIMPLE_PRESETS) as SimplePresetKey[]).map((key) => (
          <div
            key={key}
            className="flex flex-col sm:flex-row sm:items-center gap-3 border-b border-surface-border pb-3 last:border-0 last:pb-0"
          >
            <label className="flex items-center gap-2 flex-1">
              <input
                type="checkbox"
                checked={settings.presets[key].enabled}
                onChange={(e) => updatePreset(key, 'enabled', e.target.checked)}
                className="rounded border-surface-border"
              />
              <span className="text-sm">{SIMPLE_PRESETS[key]}</span>
            </label>
            <div className="flex items-center gap-2">
              <span className="text-xs text-slate-500">Port</span>
              <input
                type="number"
                value={settings.presets[key].port}
                onChange={(e) => updatePreset(key, 'port', Number(e.target.value))}
                disabled={!settings.presets[key].enabled}
                className="input w-24 disabled:opacity-50"
              />
            </div>
          </div>
        ))}
      </section>

      <section className="card-pad space-y-4">
        <h2 className="text-lg font-medium">AmneziaWG (UDP reserve)</h2>
        <label className="flex items-center gap-2">
          <input
            type="checkbox"
            checked={settings.presets.amneziawg.enabled}
            onChange={(e) => updateAWG('enabled', e.target.checked)}
            className="rounded border-surface-border"
          />
          <span className="text-sm">Enable AmneziaWG inbound</span>
        </label>
        {settings.presets.amneziawg.enabled && (
          <div className="space-y-3">
            <div>
              <label className="label">Port (UDP)</label>
              <input
                type="number"
                value={settings.presets.amneziawg.port}
                onChange={(e) => updateAWG('port', Number(e.target.value))}
                className="input w-28"
              />
            </div>
            <div className="grid gap-3 sm:grid-cols-3">
              <div>
                <label className="label">Jc (jitter packets)</label>
                <input
                  type="number"
                  value={settings.presets.amneziawg.jc}
                  onChange={(e) => updateAWG('jc', Number(e.target.value))}
                  className="input"
                />
                <p className="text-xs text-slate-500 mt-1">1–128; 0 disables obfuscation.</p>
              </div>
              <div>
                <label className="label">Jmin (ms)</label>
                <input
                  type="number"
                  value={settings.presets.amneziawg.jmin}
                  onChange={(e) => updateAWG('jmin', Number(e.target.value))}
                  className="input"
                />
              </div>
              <div>
                <label className="label">Jmax (ms)</label>
                <input
                  type="number"
                  value={settings.presets.amneziawg.jmax}
                  onChange={(e) => updateAWG('jmax', Number(e.target.value))}
                  className="input"
                />
              </div>
              <div>
                <label className="label">S1 (init padding)</label>
                <input
                  type="number"
                  value={settings.presets.amneziawg.s1}
                  onChange={(e) => updateAWG('s1', Number(e.target.value))}
                  className="input"
                />
              </div>
              <div>
                <label className="label">S2 (response padding)</label>
                <input
                  type="number"
                  value={settings.presets.amneziawg.s2}
                  onChange={(e) => updateAWG('s2', Number(e.target.value))}
                  className="input"
                />
                <p className="text-xs text-slate-500 mt-1">0 = no padding. Must not equal S1+56.</p>
              </div>
            </div>
            <p className="text-xs text-slate-500">
              S1+56 must not equal S2 — otherwise init/response handshakes share the same padded
              size and reproduce the fingerprint obfuscation hides. Jmin ≤ Jmax.
            </p>
          </div>
        )}
      </section>

      <section className="card-pad space-y-4">
        <h2 className="text-lg font-medium">Hysteria2 (UDP reserve)</h2>
        <label className="flex items-center gap-2">
          <input
            type="checkbox"
            checked={settings.presets.hysteria2.enabled}
            onChange={(e) => updateHysteria2('enabled', e.target.checked)}
            className="rounded border-surface-border"
          />
          <span className="text-sm">Enable Hysteria2 inbound</span>
        </label>
        {settings.presets.hysteria2.enabled && (
          <div className="space-y-3">
            <div>
              <label className="label">Port (UDP)</label>
              <input
                type="number"
                value={settings.presets.hysteria2.port}
                onChange={(e) => updateHysteria2('port', Number(e.target.value))}
                className="input w-28"
              />
              <p className="text-xs text-slate-500 mt-1">
                Shares UDP/443 with no conflict against Xray TCP/443.
              </p>
            </div>
            <div>
              <label className="label">Salamander obfs password</label>
              <input
                type="text"
                value={settings.presets.hysteria2.obfs_password ?? ''}
                onChange={(e) => updateHysteria2('obfs_password', e.target.value)}
                placeholder="long-random-password"
                className="input"
              />
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <div>
                <label className="label">TLS cert path</label>
                <input
                  type="text"
                  value={settings.presets.hysteria2.cert_path ?? ''}
                  onChange={(e) => updateHysteria2('cert_path', e.target.value)}
                  placeholder="./data/hysteria2/cert.pem"
                  className="input"
                />
              </div>
              <div>
                <label className="label">TLS key path</label>
                <input
                  type="text"
                  value={settings.presets.hysteria2.key_path ?? ''}
                  onChange={(e) => updateHysteria2('key_path', e.target.value)}
                  placeholder="./data/hysteria2/key.pem"
                  className="input"
                />
              </div>
            </div>
            <p className="text-xs text-slate-500">
              Leave cert/key paths empty to auto-generate a self-signed pair on reload (clients
              connect with insecure=1).
            </p>
          </div>
        )}
      </section>

      <section className="card-pad space-y-4">
        <h2 className="text-lg font-medium">Reality masking</h2>

        <div>
          <label className="label">Dest (host:port)</label>
          <div className="flex flex-col sm:flex-row gap-2">
            <input
              value={settings.reality.dest}
              onChange={(e) => updateReality('dest', e.target.value)}
              placeholder="cdn.example.com:443"
              className="input flex-1"
              data-testid="reality-dest"
            />
            <button
              type="button"
              onClick={testDest}
              disabled={testing || !settings.reality.dest}
              className="btn-secondary whitespace-nowrap"
              data-testid="test-dest"
            >
              {testing ? 'Testing…' : 'Test availability'}
            </button>
          </div>
          {testResult && (
            <div
              className={`mt-2 text-sm p-3 rounded-lg ${
                testResult.reachable ? 'alert-ok' : 'alert-error'
              }`}
              data-testid="dest-test-result"
            >
              {testResult.reachable
                ? `Reachable${testResult.status_code ? ` (HTTP ${testResult.status_code})` : ''}${
                    testResult.latency_ms ? ` — ${testResult.latency_ms}ms` : ''
                  }`
                : testResult.error || 'Destination unreachable'}
            </div>
          )}
        </div>

        <div>
          <label className="label">Server names (comma-separated)</label>
          <input
            value={settings.reality.server_names.join(', ')}
            onChange={(e) =>
              updateReality(
                'server_names',
                e.target.value
                  .split(',')
                  .map((s) => s.trim())
                  .filter(Boolean),
              )
            }
            placeholder="cdn.example.com"
            className="input"
          />
        </div>

        <div>
          <label className="label">Default fingerprint</label>
          <select
            value={settings.reality.fingerprint}
            onChange={(e) => updateReality('fingerprint', e.target.value)}
            className="input"
          >
            {FINGERPRINT_OPTIONS.map((fp) => (
              <option key={fp} value={fp}>
                {fp}
              </option>
            ))}
          </select>
        </div>
      </section>

      <section className="card-pad space-y-4">
        <h2 className="text-lg font-medium">ServerHello fragmentation</h2>
        <label className="flex items-center gap-2">
          <input
            type="checkbox"
            checked={settings.fragmentation.enabled}
            onChange={(e) =>
              setSettings((prev) => ({
                ...prev,
                fragmentation: { ...prev.fragmentation, enabled: e.target.checked },
              }))
            }
            className="rounded border-surface-border"
          />
          <span className="text-sm">Enable ServerHello fragmentation</span>
        </label>
        {settings.fragmentation.enabled && (
          <div className="space-y-3">
            <div>
              <label className="label">Strategy</label>
              <select
                value={settings.fragmentation.strategy || 'serverhello'}
                onChange={(e) =>
                  setSettings((prev) => ({
                    ...prev,
                    fragmentation: { ...prev.fragmentation, strategy: e.target.value },
                  }))
                }
                className="input"
              >
                <option value="serverhello">ServerHello only (recommended)</option>
                <option value="all">All packets (aggressive)</option>
              </select>
            </div>
            <div className="grid gap-3 sm:grid-cols-3">
              <div>
                <label className="label">Length (bytes)</label>
                <input
                  type="text"
                  value={settings.fragmentation.length || '50-100'}
                  onChange={(e) =>
                    setSettings((prev) => ({
                      ...prev,
                      fragmentation: { ...prev.fragmentation, length: e.target.value },
                    }))
                  }
                  placeholder="50-100"
                  className="input"
                />
              </div>
              <div>
                <label className="label">Delay (ms)</label>
                <input
                  type="text"
                  value={settings.fragmentation.delay || '10-20'}
                  onChange={(e) =>
                    setSettings((prev) => ({
                      ...prev,
                      fragmentation: { ...prev.fragmentation, delay: e.target.value },
                    }))
                  }
                  placeholder="10-20"
                  className="input"
                />
              </div>
              <div>
                <label className="label">Max split</label>
                <input
                  type="text"
                  value={settings.fragmentation.max_split || '2-4'}
                  onChange={(e) =>
                    setSettings((prev) => ({
                      ...prev,
                      fragmentation: { ...prev.fragmentation, max_split: e.target.value },
                    }))
                  }
                  placeholder="2-4"
                  className="input"
                />
              </div>
            </div>
            <p className="text-xs text-slate-500">
              Applied only on VLESS+TLS inbound. REALITY presets ignore fragmentation until upstream
              fix.
            </p>
          </div>
        )}
      </section>

      <button type="button" onClick={save} disabled={saving} className="btn-primary">
        {saving ? 'Saving…' : 'Save settings'}
      </button>
    </div>
  );
}
