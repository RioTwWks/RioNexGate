import type { StealthSettings } from '../types/stealth';
import { UNSAFE_DESTS, UNSAFE_FINGERPRINTS } from '../types/stealth';

interface Props {
  settings: StealthSettings;
}

interface Warning {
  message: string;
  severity: 'warning' | 'error';
}

function collectWarnings(settings: StealthSettings): Warning[] {
  const warnings: Warning[] = [];
  const { presets, reality, fragmentation } = settings;

  if (!presets.xhttp_reality.enabled && !presets.vision_reality.enabled) {
    warnings.push({
      severity: 'warning',
      message: 'No Reality transports enabled. TCP-only or TLS-only setups are easier to fingerprint.',
    });
  }

  if (presets.hysteria2.enabled && !presets.hysteria2.obfs_password) {
    warnings.push({
      severity: 'error',
      message: 'Hysteria2 is enabled but the Salamander obfs password is empty — the inbound cannot start without it.',
    });
  }

  const awg = presets.amneziawg;
  if (awg.enabled && awg.jc > 0 && awg.jmin > awg.jmax) {
    warnings.push({
      severity: 'error',
      message: `AmneziaWG Jmin (${awg.jmin}) is greater than Jmax (${awg.jmax}). Jmin must be ≤ Jmax.`,
    });
  }
  if (awg.enabled && awg.jc > 0 && awg.s2 !== 0 && awg.s1 + 56 === awg.s2) {
    warnings.push({
      severity: 'error',
      message: `AmneziaWG S2 (${awg.s2}) equals S1+56 (${awg.s1 + 56}). Init/response would share the same padded size — pick a different S2 (or 0).`,
    });
  }

  if (!presets.xhttp_reality.enabled && presets.vision_reality.enabled) {
    warnings.push({
      severity: 'warning',
      message: 'Only TCP+Vision enabled without XHTTP. Consider enabling XHTTP+Reality for better DPI resistance.',
    });
  }

  const destHost = reality.dest.replace(/:\d+$/, '').toLowerCase();
  if (UNSAFE_DESTS.some((d) => destHost.includes(d))) {
    warnings.push({
      severity: 'error',
      message: `Reality dest "${reality.dest}" is a popular target under increased DPI scrutiny. Use a lesser-known CDN or your own site.`,
    });
  }

  if (UNSAFE_FINGERPRINTS.includes(reality.fingerprint)) {
    warnings.push({
      severity: 'warning',
      message: `Fingerprint "${reality.fingerprint}" is commonly flagged. Prefer firefox or edge.`,
    });
  }

  if (fragmentation.enabled && fragmentation.strategy && fragmentation.strategy !== 'serverhello') {
    warnings.push({ severity: 'warning', message: 'Aggressive fragmentation of all packets increases PPS anomalies. Fragment only ServerHello when possible.' });
  }
  if (fragmentation.enabled && fragmentation.aggressive) {
    warnings.push({ severity: 'warning', message: 'Fragment length or strategy is aggressive. Prefer serverhello with length 50-100 and max_split 2-4.' });
  }
  if (fragmentation.enabled && fragmentation.limitation) {
    warnings.push({ severity: 'warning', message: fragmentation.limitation });
  }
  if (fragmentation.enabled && !fragmentation.applicable) {
    warnings.push({ severity: 'warning', message: 'ServerHello fragmentation is configured but not applied: enable the VLESS+TLS preset inbound.' });
  }

  if (!reality.dest) {
    warnings.push({
      severity: 'error',
      message: 'Reality dest is not configured. Clients cannot connect without a valid dest.',
    });
  }

  return warnings;
}

export function StealthWarnings({ settings }: Props) {
  const warnings = collectWarnings(settings);

  if (warnings.length === 0) {
    return <div className="alert-ok">No security warnings detected for current settings.</div>;
  }

  return (
    <div className="space-y-2">
      {warnings.map((w, i) => (
        <div key={i} className={w.severity === 'error' ? 'alert-error' : 'alert-warn'}>
          {w.message}
        </div>
      ))}
    </div>
  );
}
