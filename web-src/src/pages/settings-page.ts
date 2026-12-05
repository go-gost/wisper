import { LitElement, html, css, nothing } from 'lit';
import { customElement, state } from 'lit/decorators.js';
import { t, onLocaleChange } from '../i18n/i18n';
import { icon } from '../utils/icons';
import { getSettings, updateSettings, subscribe } from '../store/settings-store';
import { copyToClipboard } from '../utils/clipboard';
import { maskKey } from '../utils/format';
import { renderQrCanvas } from '../utils/qr';
import { GoBackend } from '../api/backend';
import type { ThemePreference, LanguagePreference, P2PSettings, QUICSettings, SmuxSettings } from '../api/types';
import '../components/app-scaffold';

const THEME_OPTIONS: { value: ThemePreference; labelKey: string }[] = [
  { value: 'system', labelKey: 'settingsThemeSystem' },
  { value: 'light', labelKey: 'settingsThemeLight' },
  { value: 'dark', labelKey: 'settingsThemeDark' },
];

const LANG_OPTIONS: { value: LanguagePreference; labelKey: string }[] = [
  { value: 'en', labelKey: 'settingsLangEn' },
  { value: 'zh', labelKey: 'settingsLangZh' },
];

const INTERVAL_OPTIONS: { value: number; labelKey: string }[] = [
  { value: 1, labelKey: 'settingsInterval1s' },
  { value: 2, labelKey: 'settingsInterval2s' },
  { value: 3, labelKey: 'settingsInterval3s' },
  { value: 5, labelKey: 'settingsInterval5s' },
  { value: 10, labelKey: 'settingsInterval10s' },
  { value: 30, labelKey: 'settingsInterval30s' },
];

/** Parse a Go duration string into seconds. Returns null when the whole
 *  string is not a valid positive-or-zero Go duration. */
function parseGoDuration(value: string): number | null {
  const v = value.trim();
  if (!v) return 0;
  const re = /(\d+(?:\.\d+)?)(ns|us|µs|ms|s|m|h)/g;
  const scale: Record<string, number> = {
    ns: 1e-9, us: 1e-6, 'µs': 1e-6, ms: 1e-3, s: 1, m: 60, h: 3600,
  };
  let total = 0;
  let end = 0;
  let m: RegExpExecArray | null;
  while ((m = re.exec(v)) !== null) {
    if (m.index !== end) return null;
    total += Number(m[1]) * scale[m[2]];
    end = re.lastIndex;
  }
  return end === v.length && end > 0 ? total : null;
}

@customElement('settings-page')
export class SettingsPage extends LitElement {
  @state() private _server = '';
  @state() private _entrypoint = '';
  @state() private _insecure = false;
  @state() private _p2pDerp = '';
  @state() private _p2pSecure = true;
  @state() private _p2pCaFile = '';
  @state() private _p2pStun = '';
  @state() private _p2pDirect = true;
  @state() private _p2pIPv6 = false;
  @state() private _p2pMode: 'kcp' | 'quic' = 'kcp';
  @state() private _p2pAdvanced = false;
  @state() private _p2pQuicMtu = '';
  @state() private _p2pQuicBatch = '';
  @state() private _p2pQuicRelayFlush = '';
  @state() private _p2pQuicKeepAlive = '';
  @state() private _p2pQuicIdle = '';
  @state() private _p2pQuicHandshake = '';
  @state() private _p2pSmuxInterval = '';
  @state() private _p2pSmuxTimeout = '';
  @state() private _showP2PKey = false;
  @state() private _qrKey = '';
  @state() private _p2pTesting = false;
  @state() private _p2pTest: { ok: boolean; latency?: number; error?: string } | null = null;
  @state() private _p2pStunTesting = false;
  @state() private _p2pStunTest: { ok: boolean; mapped?: string; latency?: number; error?: string } | null = null;
  @state() private _p2pPublicKey = '';
  @state() private _p2pRunning = false;
  @state() private _p2pTransport: { direct: number; derp: number; attempts: number; success: number } | null = null;
  @state() private _showResetKeyDialog = false;
  @state() private _resettingKey = false;
  @state() private _doctor = '';
  @state() private _doctorLoading = false;
  @state() private _theme: ThemePreference = 'system';
  @state() private _lang: LanguagePreference = 'en';
  @state() private _statsInterval = 3;
  @state() private _inspectorUrl = '';
  @state() private _inspectorConnected = false;
  @state() private _inspectorTested = false;
  @state() private _snackbar = '';
  @state() private _saving = false;
  @state() private _version = '';

  private _unsubs: (() => void)[] = [];
  private _backend = new GoBackend();

  connectedCallback() {
    super.connectedCallback();
    const s = getSettings();
    this._server = s.server;
    this._entrypoint = s.entrypoint;
    this._insecure = s.insecure;
    this._p2pDerp = s.p2p?.derp || '';
    this._p2pSecure = s.p2p?.secure ?? true;
    this._p2pCaFile = s.p2p?.ca_file || '';
    this._p2pStun = s.p2p?.stun || '';
    this._p2pDirect = s.p2p?.direct ?? true;
    this._p2pIPv6 = s.p2p?.ipv6 ?? false;
    this._applyP2PAdvanced(s.p2p);
    this._theme = s.theme;
    this._lang = s.lang;
    this._statsInterval = s.stats_interval || 1;
    this._inspectorUrl = s.inspector_url || '';

    this._unsubs.push(
      subscribe(() => {
        const s2 = getSettings();
        this._server = s2.server;
        this._entrypoint = s2.entrypoint;
        this._insecure = s2.insecure;
        this._p2pDerp = s2.p2p?.derp || '';
        this._p2pSecure = s2.p2p?.secure ?? true;
        this._p2pCaFile = s2.p2p?.ca_file || '';
        this._p2pStun = s2.p2p?.stun || '';
        this._p2pDirect = s2.p2p?.direct ?? true;
        this._p2pIPv6 = s2.p2p?.ipv6 ?? false;
        this._applyP2PAdvanced(s2.p2p);
        this._theme = s2.theme;
        this._lang = s2.lang;
        this._statsInterval = s2.stats_interval || 1;
        this._inspectorUrl = s2.inspector_url || '';
        this.requestUpdate();
        this._fetchP2PIdentity();
      }),
      onLocaleChange(() => this.requestUpdate()),
    );

    this._fetchVersion();
    this._fetchP2PIdentity();
  }

  private async _fetchVersion(): Promise<void> {
    try {
      const v = await this._backend.getVersion();
      this._version = v.version;
    } catch {
      this._version = '';
    }
  }

  private async _fetchP2PIdentity(keepOnError = false): Promise<void> {
    try {
      const id = await this._backend.getP2PIdentity();
      this._p2pPublicKey = id.public_key;
      this._p2pRunning = id.running;
      this._p2pTransport = id.running
        ? { direct: id.direct_peers, derp: id.derp_peers, attempts: id.punch_attempts, success: id.punch_success }
        : null;
    } catch {
      if (keepOnError) return;
      this._p2pPublicKey = '';
      this._p2pRunning = false;
      this._p2pTransport = null;
    }
  }

  private async _testP2P() {
    this._p2pTesting = true;
    this._p2pTest = null;
    try {
      const res = await this._backend.testP2PRelay({
        derp: this._p2pDerp,
        secure: this._p2pSecure,
        ca_file: this._p2pCaFile,
      });
      this._p2pTest = { ok: res.ok, latency: res.latency_ms, error: res.error };
    } catch (e) {
      this._p2pTest = { ok: false, error: String(e) };
    }
    this._p2pTesting = false;
  }

  private async _testStun() {
    this._p2pStunTesting = true;
    this._p2pStunTest = null;
    try {
      const res = await this._backend.testP2PStun({ stun: this._p2pStun });
      this._p2pStunTest = { ok: res.ok, mapped: res.mapped, latency: res.latency_ms, error: res.error };
    } catch (e) {
      this._p2pStunTest = { ok: false, error: String(e) };
    }
    this._p2pStunTesting = false;
  }

  /** _renderProbeRow is the shared "test this endpoint" row: a status dot with
   *  the last result, and the button that runs the probe. */
  private _renderProbeRow(
    test: { ok: boolean; latency?: number; error?: string } | null,
    testing: boolean,
    detail: string,
    onTest: () => void,
  ) {
    return html`
      <div style="display:flex;align-items:center;justify-content:space-between;font-size:var(--font-sm);padding-top:8px;">
        <span style="display:flex;align-items:center;gap:6px;color:var(--text-muted);">
          <span style="width:8px;height:8px;border-radius:50%;background:${test ? (test.ok ? 'var(--green)' : 'var(--red)') : 'var(--text-muted)'};display:inline-block;"></span>
          ${test
            ? (test.ok
                ? `${t('p2pTestOk')}${test.latency != null ? ` · ${test.latency} ms` : ''}${detail}`
                : t('p2pTestFailed'))
            : t('p2pUntested')}
        </span>
        <button class="save-btn" style="width:auto;padding:6px 16px;margin:0;"
          ?disabled=${testing} @click=${onTest}>
          ${testing ? t('p2pTesting') : t('p2pTest')}
        </button>
      </div>
      ${test && !test.ok ? html`<p class="p2p-warning">${test.error ?? ''}</p>` : nothing}
    `;
  }

  private async _copyP2PKey() {
    await copyToClipboard(this._p2pPublicKey);
    this._showSnackbar(t('copiedToClipboard'));
  }

  /** _resetP2PKey rotates the identity and shows it: the value just changed,
   *  so hiding it would only make the user click reveal. A timeout or a dropped
   *  response is not proof of failure — the server may have finished — so the
   *  error path re-reads the identity before reporting one. */
  private async _resetP2PKey() {
    const before = this._p2pPublicKey;
    this._resettingKey = true;
    try {
      const res = await this._backend.resetP2PIdentity();
      this._p2pPublicKey = res.public_key;
      this._p2pRunning = res.running;
      this._p2pTransport = res.running
        ? { direct: res.direct_peers, derp: res.derp_peers, attempts: res.punch_attempts, success: res.punch_success }
        : null;
      this._showP2PKey = true;
      this._showResetKeyDialog = false;
      this._showSnackbar(t('p2pKeyResetDone'));
      this._reconcileP2PIdentity();
    } catch (e) {
      // A timeout or dropped response is not proof of failure: the server may
      // have finished. Re-read (with a short retry, since a request can still
      // be queued behind the mutex) before telling the user it failed — a
      // retry of a rotation that already happened would rotate it again.
      for (const wait of [0, 400, 1200]) {
        if (wait) await new Promise<void>((resolve) => setTimeout(resolve, wait));
        await this._fetchP2PIdentity(true);
        if (before && this._p2pPublicKey && this._p2pPublicKey !== before) {
          this._showResetKeyDialog = false;
          this._showSnackbar(t('p2pKeyResetDone'));
          this._reconcileP2PIdentity();
          return;
        }
      }
      this._showSnackbar(`${t('p2pKeyResetFailed')}: ${e}`);
    } finally {
      this._resettingKey = false;
    }
  }

  /** _reconcileP2PIdentity re-reads the status right away and again after the
   *  Android tun entrypoint's asynchronous restart has had time to acquire the
   *  host — otherwise the first read lands in the gap and reports idle. The
   *  device wait can take several seconds, hence the second delay. */
  private _reconcileP2PIdentity() {
    void this._fetchP2PIdentity(true);
    for (const wait of [1500, 5000]) {
      setTimeout(() => { void this._fetchP2PIdentity(true); }, wait);
    }
  }

  /** _runDoctor fetches the diagnostic report. In-process, so the relay's
   *  liveness and the per-peer snapshot are complete — unlike the CLI's. */
  private async _runDoctor() {
    this._doctorLoading = true;
    try {
      this._doctor = await this._backend.getP2PDoctor();
    } catch (e) {
      this._doctor = String(e);
    }
    this._doctorLoading = false;
  }

  private async _copyDoctor() {
    await copyToClipboard(this._doctor);
    this._showSnackbar(t('copiedToClipboard'));
  }

  updated(changed: Map<string, unknown>) {
    if (changed.has('_qrKey') && this._qrKey) {
      const canvas = this.renderRoot.querySelector('#qrCanvas') as HTMLCanvasElement | null;
      renderQrCanvas(canvas, this._qrKey);
    }
  }

  disconnectedCallback() {
    super.disconnectedCallback();
    for (const fn of this._unsubs) fn();
    if (this._livenessTimer) clearTimeout(this._livenessTimer);
  }

  private _navigate(path: string) {
    window.history.pushState({}, '', path);
    window.dispatchEvent(new PopStateEvent('popstate'));
  }

  private _showSnackbar(msg: string) {
    this._snackbar = msg;
    setTimeout(() => {
      this._snackbar = '';
      this.requestUpdate();
    }, 2000);
  }

  /** _applyP2PAdvanced loads the transport-dependent advanced values without
   *  touching the disclosure state, so a settings refresh does not collapse an
   *  open Advanced panel. */
  private _applyP2PAdvanced(p2p?: P2PSettings) {
    this._p2pMode = p2p?.transport === 'quic' ? 'quic' : 'kcp';
    this._p2pQuicMtu = p2p?.quic?.mtu ? String(p2p.quic.mtu) : '';
    this._p2pQuicBatch = p2p?.quic?.relay_batch_bytes ? String(p2p.quic.relay_batch_bytes) : '';
    this._p2pQuicRelayFlush = p2p?.quic?.relay_flush || '';
    this._p2pQuicKeepAlive = p2p?.quic?.keep_alive || '';
    this._p2pQuicIdle = p2p?.quic?.idle || '';
    this._p2pQuicHandshake = p2p?.quic?.handshake_timeout || '';
    this._p2pSmuxInterval = p2p?.timeouts?.smux?.interval || '';
    this._p2pSmuxTimeout = p2p?.timeouts?.smux?.timeout || '';
  }

  private _quicPayload(): QUICSettings | undefined {
    const q: QUICSettings = {};
    if (this._p2pQuicMtu.trim()) q.mtu = Number(this._p2pQuicMtu);
    if (this._p2pQuicBatch.trim()) q.relay_batch_bytes = Number(this._p2pQuicBatch);
    if (this._p2pQuicRelayFlush.trim()) q.relay_flush = this._p2pQuicRelayFlush.trim();
    if (this._p2pQuicKeepAlive.trim()) q.keep_alive = this._p2pQuicKeepAlive.trim();
    if (this._p2pQuicIdle.trim()) q.idle = this._p2pQuicIdle.trim();
    if (this._p2pQuicHandshake.trim()) q.handshake_timeout = this._p2pQuicHandshake.trim();
    return Object.keys(q).length ? q : undefined;
  }

  private _smuxPayload(): SmuxSettings | undefined {
    const s: SmuxSettings = {};
    if (this._p2pSmuxInterval.trim()) s.interval = this._p2pSmuxInterval.trim();
    if (this._p2pSmuxTimeout.trim()) s.timeout = this._p2pSmuxTimeout.trim();
    return Object.keys(s).length ? s : undefined;
  }

  /** _advancedError mirrors the server-side parser so an invalid advanced
   *  value is caught before the save can restart the p2p host. */
  private _advancedError(): string | null {
    const intField = (v: string): number | null => {
      if (!v.trim()) return null;
      const n = Number(v);
      return Number.isInteger(n) ? n : NaN;
    };
    const mtu = intField(this._p2pQuicMtu);
    if (mtu !== null && (Number.isNaN(mtu) || mtu < 1200 || mtu > 1452)) {
      return t('settingsQUICMTUInvalid');
    }
    const batch = intField(this._p2pQuicBatch);
    if (batch !== null && (Number.isNaN(batch) || batch < 1 || batch > 65536)) {
      return t('settingsQUICBatchInvalid');
    }
    const durField = (v: string): number | null => {
      if (!v.trim()) return null;
      const parsed = parseGoDuration(v);
      return parsed === null ? NaN : parsed;
    };
    const flush = durField(this._p2pQuicRelayFlush);
    if (flush !== null && (Number.isNaN(flush) || flush < 0)) {
      return t('settingsDurationInvalid', { field: t('settingsQUICRelayFlush') });
    }
    const keepAlive = durField(this._p2pQuicKeepAlive);
    if (keepAlive !== null && (Number.isNaN(keepAlive) || keepAlive < 0)) {
      return t('settingsDurationInvalid', { field: t('settingsQUICKeepAlive') });
    }
    const idle = durField(this._p2pQuicIdle);
    if (idle !== null && (Number.isNaN(idle) || idle < 0)) {
      return t('settingsDurationInvalid', { field: t('settingsQUICIdle') });
    }
    const handshake = durField(this._p2pQuicHandshake);
    if (handshake !== null && (Number.isNaN(handshake) || handshake < 0)) {
      return t('settingsDurationInvalid', { field: t('settingsQUICHandshake') });
    }
    const effKeepAlive = keepAlive || 15;
    const effIdle = idle || 45;
    if (effIdle <= effKeepAlive) {
      return t('settingsQUICIdleInvalid');
    }

    const interval = durField(this._p2pSmuxInterval);
    if (interval !== null && (Number.isNaN(interval) || interval < 0)) {
      return t('settingsDurationInvalid', { field: t('settingsSmuxInterval') });
    }
    const timeout = durField(this._p2pSmuxTimeout);
    if (timeout !== null && (Number.isNaN(timeout) || timeout < 0)) {
      return t('settingsDurationInvalid', { field: t('settingsSmuxTimeout') });
    }
    const effInterval = interval || 3;
    const effTimeout = timeout || 15;
    if (effTimeout < 2 * effInterval) {
      return t('settingsSmuxTimeoutInvalid');
    }
    return null;
  }

  private async _saveSettings() {
    const advancedError = this._advancedError();
    if (advancedError) {
      this._showSnackbar(advancedError);
      return;
    }
    const smux = this._smuxPayload();
    this._saving = true;
    try {
      await updateSettings({
        server: this._server,
        entrypoint: this._entrypoint,
        insecure: this._insecure,
        p2p: {
          derp: this._p2pDerp,
          secure: this._p2pSecure,
          ca_file: this._p2pCaFile,
          stun: this._p2pStun,
          direct: this._p2pDirect,
          ipv6: this._p2pIPv6,
          transport: this._p2pMode,
          quic: this._quicPayload(),
          timeouts: smux ? { smux } : undefined,
        },
      });
      this._showSnackbar('✓ ' + t('saved'));
    } catch {
      this._showSnackbar(t('saveFailed'));
    }
    this._saving = false;
  }

  private async _setTheme(theme: ThemePreference) {
    this._theme = theme;
    this.requestUpdate();
    this._showSnackbar('✓ ' + t(THEME_OPTIONS.find(o => o.value === theme)?.labelKey ?? 'settingsThemeSystem'));
    try {
      await updateSettings({ theme });
    } catch {
      // UI already updated optimistically
    }
  }

  private async _setLang(lang: LanguagePreference) {
    this._lang = lang;
    this.requestUpdate();
    this._showSnackbar('✓ ' + t(LANG_OPTIONS.find(o => o.value === lang)?.labelKey ?? 'settingsLangEn'));
    try {
      await updateSettings({ lang });
    } catch {
      // UI already updated optimistically
    }
  }

  private async _setInterval(secs: number) {
    this._statsInterval = secs;
    this.requestUpdate();
    this._showSnackbar('✓ ' + t(INTERVAL_OPTIONS.find(o => o.value === secs)?.labelKey ?? 'settingsInterval1s'));
    try {
      await updateSettings({ stats_interval: secs });
    } catch {
      // UI already updated optimistically
    }
  }

  private _livenessTimer: ReturnType<typeof setTimeout> | null = null;

  private _onInspectorUrlChange(url: string) {
    this._inspectorUrl = url;
    if (this._livenessTimer) clearTimeout(this._livenessTimer);
    this._livenessTimer = setTimeout(() => this._checkLiveness(), 500);
  }

  private async _checkLiveness() {
    if (!this._inspectorUrl) {
      this._inspectorConnected = false;
      this._inspectorTested = false;
      return;
    }
    try {
      const res = await fetch(`${this._inspectorUrl.replace(/\/$/, '')}/liveness`);
      this._inspectorConnected = res.ok;
      this._inspectorTested = true;
    } catch {
      this._inspectorConnected = false;
      this._inspectorTested = true;
    }
    this.requestUpdate();
  }

  private async _saveInspectorUrl() {
    try {
      await updateSettings({ inspector_url: this._inspectorUrl });
      this._showSnackbar('✓ ' + t('saved'));
    } catch {
      this._showSnackbar(t('saveFailed'));
    }
  }

  private _cycleOption<T>(current: T, options: T[]): T {
    const idx = options.indexOf(current);
    return options[(idx + 1) % options.length];
  }

  static styles = css`
    /* ── Back nav ── */
    .back-btn {
      background: none; border: none; cursor: pointer;
      color: var(--text); padding: 4px; border-radius: var(--radius-sm);
      display: flex; align-items: center;
    }
    .back-btn:hover { background: var(--border-subtle); }

    .page-title { font-size: var(--font-md); font-weight: 600; flex: 1; }

    /* ── App info ── */
    .app-info {
      text-align: center;
      padding: 28px 16px 20px;
    }
    .app-logo {
      width: 64px; height: 64px;
      border-radius: 50%;
      background: #000;
      margin: 0 auto 12px;
      display: flex;
      align-items: center;
      justify-content: center;
    }
    .app-logo img {
      width: 36px;
      height: 36px;
      object-fit: contain;
      display: block;
    }
    .app-name {
      font-size: var(--font-md); font-weight: 600;
      color: var(--text); margin-bottom: 2px;
    }
    .app-version {
      font-size: var(--font-sm); color: var(--text-muted);
      margin-top: 4px;
    }
    .settings-links {
      display: flex;
      justify-content: center;
      gap: 18px;
      margin-top: 12px;
    }
    .settings-links a {
      display: inline-flex;
      align-items: center;
      gap: 4px;
      font-size: var(--font-sm);
      color: var(--accent);
      text-decoration: none;
      transition: opacity var(--transition-fast);
    }
    .settings-links a:hover {
      opacity: 0.75;
    }
    .settings-links svg {
      width: 15px;
      height: 15px;
    }
    .app-tagline {
      font-size: var(--font-sm); color: var(--text-muted);
    }

    /* ── Section ── */
    .section { padding: 0 16px 16px; }
    .section-title {
      font-size: var(--font-sm); font-weight: 600;
      color: var(--text-secondary);
      margin-bottom: 8px;
    }

    /* ── Card ── */
    .card {
      background: var(--surface);
      border-radius: var(--radius-lg);
      border: 1px solid var(--border-subtle);
      overflow: hidden;
    }
    .card-padded { padding: 16px; }

    /* ── Form ── */
    .form-group { margin-bottom: 12px; }
    .form-group:last-child { margin-bottom: 0; }
    .form-label {
      display: block;
      font-size: var(--font-sm); font-weight: 500;
      color: var(--text-muted);
      margin-bottom: 4px;
      text-transform: uppercase;
      letter-spacing: 0.5px;
    }
    .form-input {
      width: 100%; padding: 10px 12px;
      border: 1px solid var(--border);
      border-radius: var(--radius-md);
      background: var(--surface); color: var(--text);
      font-size: var(--font-sm); font-family: inherit; outline: none;
      box-sizing: border-box;
      transition: border-color var(--transition-fast);
    }
    .form-input:focus { border-color: var(--accent); }
    .hint {
      font-size: var(--font-sm); color: var(--text-muted); margin-top: 2px;
    }

    /* ── P2P identity ── */
    .p2p-warning {
      color: var(--red);
      font-size: var(--font-xs);
      line-height: 1.5;
      margin-top: 6px;
    }
    .reset-key-btn {
      margin-top: 10px;
      padding: 6px 14px;
      border-radius: var(--radius-pill);
      border: 1px solid var(--red);
      background: transparent;
      color: var(--red);
      font-size: var(--font-sm);
      font-family: inherit;
      cursor: pointer;
    }
    .reset-key-btn:hover { background: var(--red-bg); }
    /* The P2P card groups its rows explicitly (identity / relay / TLS /
       direct); a divider marks each boundary so the groups do not run
       together. The switch rows' own list border would double the line. */
    .p2p-divider {
      border-top: 1px solid var(--border-subtle);
      margin: 16px 0;
    }
    .advanced-btn {
      display: flex; align-items: center; justify-content: space-between;
      width: 100%; padding: 8px 0; border: none; background: none;
      color: var(--text-muted); font-family: inherit; font-size: var(--font-sm);
      cursor: pointer;
    }
    .advanced-btn:hover { color: var(--text); }
    .advanced-btn svg { width: 16px; height: 16px; }
    .advanced-fields {
      padding: 8px 12px 0;
      margin-bottom: 4px;
      border-left: 2px solid var(--border-subtle);
    }
    .switch-row.p2p-switch { border-bottom: none; }
    .identity-key {
      flex: 1;
      font-family: 'SF Mono', 'Fira Code', 'Consolas', monospace;
      font-size: var(--font-sm);
      color: var(--text);
      word-break: break-all;
    }
    /* A hidden key stays one line however long it is (a masked key is as long as
       the key it hides), the way the entrypoint detail page already shows a
       masked peer. Revealed, it wraps: that is when it is meant to be read. */
    .identity-key.masked {
      white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
    }
    .identity-key.muted { color: var(--text-muted); }
    .copy-btn-mini {
      background: none; border: none; cursor: pointer;
      padding: 2px; color: var(--text-muted); display: flex;
      border-radius: 3px;
    }
    .copy-btn-mini:hover { background: var(--border-subtle); color: var(--text); }

    /* ── Doctor report ── */
    .doctor-output {
      margin: 12px 0 0;
      padding: 12px;
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: var(--radius-md);
      font-family: 'SF Mono', 'Fira Code', 'Consolas', monospace;
      font-size: var(--font-xs);
      line-height: 1.4;
      color: var(--text);
      /* Wrap instead of scrolling sideways: a long relay error or a peer key
         must not widen the box (pre-wrap keeps the leading spaces, so the
         report's label alignment survives). */
      white-space: pre-wrap;
      overflow-wrap: anywhere;
      overflow-x: hidden;
      overflow-y: auto;
      max-height: 420px;
      /* A shadow root inherits no global scrollbar styling, so the browser
         default (a light strip on the dark theme) is overridden here. */
      scrollbar-width: thin;
      scrollbar-color: var(--border) transparent;
    }
    .doctor-output::-webkit-scrollbar { width: 8px; height: 8px; }
    .doctor-output::-webkit-scrollbar-track { background: transparent; }
    .doctor-output::-webkit-scrollbar-thumb {
      background: var(--border);
      border-radius: 4px;
    }
    .doctor-output::-webkit-scrollbar-thumb:hover { background: var(--text-muted); }

    /* ── Switch ── */
    .switch-row {
      display: flex; align-items: center; justify-content: space-between;
      padding: 10px 0; border-bottom: 1px solid var(--border-subtle);
    }
    .switch-row:last-child { border-bottom: none; }
    .switch-label { font-size: var(--font-sm); color: var(--text); }
    .switch-desc { font-size: var(--font-sm); color: var(--text-muted); }
    .switch {
      width: 40px; height: 22px; border-radius: 11px;
      background: var(--border); position: relative;
      cursor: pointer; transition: background var(--transition-fast);
      flex-shrink: 0;
    }
    .switch.on { background: var(--accent); }
    .switch-knob {
      width: 18px; height: 18px; border-radius: 50%;
      background: #fff; position: absolute; top: 2px; left: 2px;
      transition: left var(--transition-fast);
      box-shadow: 0 1px 2px rgba(0,0,0,0.15);
    }
    .switch.on .switch-knob { left: 20px; }

    /* ── Selector rows ── */
    .selector-row {
      display: flex; align-items: center; justify-content: space-between;
      padding: 12px 16px; border-bottom: 1px solid var(--border-subtle);
      cursor: pointer;
    }
    .selector-row:last-child { border-bottom: none; }
    .selector-row:hover { background: var(--border-subtle); }
    .selector-label { font-size: var(--font-sm); color: var(--text); }
    .selector-value {
      display: flex; align-items: center; gap: 4px;
      color: var(--text-muted); font-size: var(--font-sm);
    }

    /* ── Save button ── */
    .save-btn {
      width: 100%; padding: 10px;
      border-radius: var(--radius-md);
      border: none;
      background: var(--accent); color: var(--accent-fg);
      font-size: var(--font-sm); font-weight: 500; cursor: pointer;
      font-family: inherit;
      margin-top: 12px;
      transition: opacity var(--transition-fast);
      display: inline-flex; align-items: center; justify-content: center; gap: 6px;
    }
    .save-btn:hover { opacity: 0.85; }
    .save-btn:disabled { opacity: 0.5; cursor: default; }

    /* ── QR dialog ── */
    .dialog-overlay {
      position: fixed;
      inset: 0;
      background: rgba(0, 0, 0, 0.45);
      display: flex;
      align-items: center;
      justify-content: center;
      z-index: 100;
    }
    .dialog-box {
      background: var(--surface);
      border: 1px solid var(--border-subtle);
      border-radius: var(--radius-lg);
      padding: 20px;
      width: min(90vw, 360px);
      display: flex;
      flex-direction: column;
      gap: 12px;
    }
    .dialog-title {
      font-size: var(--font-md);
      font-weight: 600;
    }
    .dialog-message {
      font-size: var(--font-sm);
      line-height: 1.5;
      color: var(--text-muted);
    }
    .dialog-actions {
      display: flex;
      justify-content: flex-end;
      gap: 8px;
    }
    .dialog-btn {
      padding: 6px 14px;
      border-radius: var(--radius-pill);
      border: none;
      cursor: pointer;
      font-size: var(--font-sm);
      font-family: inherit;
    }
    .dialog-btn.cancel {
      background: var(--border-subtle);
      color: var(--text);
    }
    .dialog-btn.danger {
      background: var(--red);
      color: #fff;
    }
    .dialog-btn:disabled { opacity: 0.5; cursor: default; }
    .qr-body {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: 12px;
      margin: 16px 0;
    }
    .qr-body canvas {
      width: 200px;
      height: 200px;
      background: #fff;
      border-radius: var(--radius-sm);
      padding: 8px;
      box-sizing: border-box;
      image-rendering: pixelated;
    }
    .qr-text {
      font-family: 'SF Mono', 'Fira Code', 'Consolas', monospace;
      font-size: var(--font-xs);
      color: var(--text-secondary);
      text-align: center;
      word-break: break-all;
      line-height: 1.4;
      max-width: 100%;
    }

    /* ── Toast ── */
    .toast {
      position: fixed; top: 60px; left: 50%; transform: translateX(-50%);
      background: var(--surface); color: var(--text);
      padding: 10px 20px; border-radius: var(--radius-lg);
      box-shadow: 0 4px 12px rgba(0,0,0,0.15);
      font-size: var(--font-sm); z-index: 100;
      animation: toast-in 0.3s ease;
    }
    @keyframes toast-in {
      from { opacity: 0; transform: translateX(-50%) translateY(-12px); }
      to   { opacity: 1; transform: translateX(-50%) translateY(0); }
    }
  `;

  render() {
    return html`
      <app-scaffold>
        <!-- AppBar -->
        <div slot="appBar" style="display:flex;align-items:center;gap:8px;">
          <button class="back-btn" @click=${() => this._navigate('/')}>
            ${icon('chevron-left')}
          </button>
          <span class="page-title">${t('settingsTitle')}</span>
        </div>

        <!-- App Info -->
        <div class="app-info">
          <div class="app-logo">
            <img src="/logo.png" alt="Wisper" />
          </div>
          <div class="app-name">${t('appName')}</div>
          <div class="app-tagline">${t('appSubtitle')}</div>
          <div class="app-version">${this._version ? `v${this._version}` : ''}</div>
          <div class="settings-links">
            <a href="https://wisper.gost.run/" target="_blank" rel="noopener" title="${t('linkHome')}">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
              <span>${t('linkHome')}</span>
            </a>
            <a href="https://github.com/go-gost/wisper" target="_blank" rel="noopener" title="GitHub">
              <svg viewBox="0 0 24 24" fill="currentColor"><path d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.531 1.032 1.531 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0112 6.844c.85.004 1.705.115 2.504.337 1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.019 10.019 0 0022 12.017C22 6.484 17.522 2 12 2z"/></svg>
              <span>GitHub</span>
            </a>
            <a href="https://t.me/gogost" target="_blank" rel="noopener" title="Telegram">
              <svg viewBox="0 0 24 24" fill="currentColor"><path d="M21.94 4.6L3.2 11.37c-1.06.43-1.05 1.95.02 2.36l4.46 1.7 1.72 5.45c.36 1.13 1.78 1.31 2.4.31l2.45-3.87 4.36 3.23c.83.61 2.01.13 2.13-.92l1.9-13.94c.13-1-.76-1.77-1.7-1.42z"/></svg>
              <span>Telegram</span>
            </a>
          </div>
        </div>

        <!-- Server Configuration -->
        <div class="section">
          <div class="section-title">${t('settingsServerConfig')}</div>
          <div class="card">
            <div class="card-padded">
              <div class="form-group">
                <label class="form-label">${t('settingsServer')}</label>
                <input class="form-input" .value=${this._server}
                  placeholder=${t('settingsServerHint')}
                  @input=${(e: Event) => { this._server = (e.target as HTMLInputElement).value; }}>
              </div>
              <div class="form-group">
                <label class="form-label">${t('settingsEntrypoint')}</label>
                <input class="form-input" .value=${this._entrypoint}
                  placeholder=${t('settingsEntrypointHint')}
                  @input=${(e: Event) => { this._entrypoint = (e.target as HTMLInputElement).value; }}>
              </div>
              <div class="switch-row" style="border-bottom:none;">
                <div>
                  <div class="switch-label">${t('settingsInsecure')}</div>
                  <div class="switch-desc">${t('settingsInsecureDesc')}</div>
                </div>
                <div class="switch ${this._insecure ? 'on' : ''}"
                  @click=${() => { this._insecure = !this._insecure; }}>
                  <div class="switch-knob"></div>
                </div>
              </div>
              <button class="save-btn" ?disabled=${this._saving} @click=${this._saveSettings}>
                ${icon('check')} ${t('btnSave')}
              </button>
            </div>
          </div>
        </div>

        <!-- P2P -->
        <div class="section">
          <div class="section-title">${t('settingsP2P')}</div>
          <div class="card">
            <div class="card-padded">
              <div class="form-group">
                <label class="form-label">${t('p2pIdentity')}</label>
                <div style="display:flex;align-items:center;gap:8px;">
                  <span class="identity-key ${this._showP2PKey ? '' : 'masked'}">${this._showP2PKey ? this._p2pPublicKey : maskKey(this._p2pPublicKey)}</span>
                  <button class="copy-btn-mini" title="${t('qrCode')}" @click=${() => { this._qrKey = this._p2pPublicKey; }}>
                    ${icon('qr')}
                  </button>
                  <button class="copy-btn-mini" title="${t('btnCopy')}" @click=${() => this._copyP2PKey()}>
                    ${icon('copy')}
                  </button>
                  <button class="copy-btn-mini" title="${this._showP2PKey ? t('hideKey') : t('revealKey')}"
                    @click=${() => { this._showP2PKey = !this._showP2PKey; }}>
                    ${icon(this._showP2PKey ? 'eye-off' : 'eye')}
                  </button>
                </div>
                <p class="hint">${t('p2pIdentityHint')}</p>
                ${this._p2pRunning ? '' : html`<p class="hint">${t('p2pIdentityIdle')}</p>`}
                ${this._p2pTransport
                  ? html`<p class="hint">
                      ${t('p2pTransport')}: ${t('p2pTransportDirect')} ${this._p2pTransport.direct} ·
                      ${t('p2pTransportRelay')} ${this._p2pTransport.derp}
                      ${this._p2pTransport.attempts > 0
                        ? html`· ${t('p2pTransportPunch')} ${this._p2pTransport.success}/${this._p2pTransport.attempts}`
                        : nothing}
                    </p>`
                  : nothing}
                <button class="reset-key-btn" @click=${() => { this._showResetKeyDialog = true; }}>
                  ${t('p2pKeyReset')}
                </button>
              </div>

              <div class="p2p-divider"></div>

              <div class="form-group">
                <label class="form-label">${t('settingsP2PDerp')}</label>
                <input class="form-input" .value=${this._p2pDerp}
                  placeholder="wss://derp.gost.run/derp"
                  @input=${(e: Event) => { this._p2pDerp = (e.target as HTMLInputElement).value; this._p2pTest = null; }}>
              </div>
              ${this._renderProbeRow(this._p2pTest, this._p2pTesting, '', () => this._testP2P())}

              <div class="p2p-divider"></div>

              <div class="switch-row p2p-switch">
                <div>
                  <div class="switch-label">${t('settingsP2PSecure')}</div>
                  <div class="switch-desc">${t('settingsP2PSecureDesc')}</div>
                </div>
                <div class="switch ${this._p2pSecure ? 'on' : ''}"
                  @click=${() => { this._p2pSecure = !this._p2pSecure; this._p2pTest = null; }}>
                  <div class="switch-knob"></div>
                </div>
              </div>
              <div class="form-group">
                <label class="form-label">${t('settingsP2PCAFile')}</label>
                <input class="form-input" .value=${this._p2pCaFile}
                  placeholder="/path/to/ca.pem"
                  @input=${(e: Event) => { this._p2pCaFile = (e.target as HTMLInputElement).value; this._p2pTest = null; }}>
                <p class="hint">${t('settingsP2PCAFileHint')}</p>
              </div>

              <div class="p2p-divider"></div>

              <div class="switch-row p2p-switch">
                <div>
                  <div class="switch-label">${t('settingsP2PDirect')}</div>
                  <div class="switch-desc">${t('settingsP2PDirectDesc')}</div>
                </div>
                <div class="switch ${this._p2pDirect ? 'on' : ''}"
                  @click=${() => { this._p2pDirect = !this._p2pDirect; }}>
                  <div class="switch-knob"></div>
                </div>
              </div>
              <div class="switch-row p2p-switch">
                <div>
                  <div class="switch-label">${t('settingsP2PIPv6')}</div>
                  <div class="switch-desc">${t('settingsP2PIPv6Desc')}</div>
                </div>
                <div class="switch ${this._p2pIPv6 ? 'on' : ''}"
                  @click=${() => { this._p2pIPv6 = !this._p2pIPv6; }}>
                  <div class="switch-knob"></div>
                </div>
              </div>
              <div class="form-group">
                <label class="form-label">${t('settingsP2PStun')}</label>
                <input class="form-input" .value=${this._p2pStun}
                  list="p2p-stun-presets"
                  placeholder="derp.gost.run:3478"
                  @input=${(e: Event) => {
                    this._p2pStun = (e.target as HTMLInputElement).value;
                    this._p2pStunTest = null;
                  }}>
                <datalist id="p2p-stun-presets">
                  <option value="stun.cloudflare.com:3478"></option>
                  <option value="stun.l.google.com:19302"></option>
                </datalist>
                <p class="hint">${t('settingsP2PStunHint')}</p>
                ${this._renderProbeRow(
                  this._p2pStunTest,
                  this._p2pStunTesting,
                  this._p2pStunTest?.mapped ? ` · ${t('p2pStunMapped')} ${this._p2pStunTest.mapped}` : '',
                  () => this._testStun(),
                )}
              </div>

              <div class="p2p-divider"></div>

              <div class="form-group">
                <label class="form-label">${t('settingsP2PTransport')}</label>
                <select class="form-input" .value=${this._p2pMode}
                  @change=${(e: Event) => {
                    this._p2pMode = (e.target as HTMLSelectElement).value === 'quic' ? 'quic' : 'kcp';
                  }}>
                  <option value="kcp">${t('settingsTransportKCP')}</option>
                  <option value="quic">${t('settingsTransportQUIC')}</option>
                </select>
                <p class="hint">${this._p2pMode === 'quic'
                  ? t('settingsTransportQUICHint')
                  : t('settingsTransportKCPHint')}</p>
              </div>

              <button class="advanced-btn" @click=${() => { this._p2pAdvanced = !this._p2pAdvanced; }}>
                <span>${t('settingsAdvanced')}</span>
                ${icon(this._p2pAdvanced ? 'chevron-up' : 'chevron-down')}
              </button>
              ${this._p2pAdvanced
                ? html`<div class="advanced-fields">
                    ${this._p2pMode === 'kcp'
                      ? html`
                          <p class="hint">${t('settingsSmuxHint')}</p>
                          <div class="form-group">
                            <label class="form-label">${t('settingsSmuxInterval')}</label>
                            <input class="form-input" .value=${this._p2pSmuxInterval}
                              placeholder="3s"
                              @input=${(e: Event) => { this._p2pSmuxInterval = (e.target as HTMLInputElement).value; }}>
                          </div>
                          <div class="form-group">
                            <label class="form-label">${t('settingsSmuxTimeout')}</label>
                            <input class="form-input" .value=${this._p2pSmuxTimeout}
                              placeholder="15s"
                              @input=${(e: Event) => { this._p2pSmuxTimeout = (e.target as HTMLInputElement).value; }}>
                          </div>
                        `
                      : html`
                          <p class="hint">${t('settingsQUICHint')}</p>
                          <div class="form-group">
                            <label class="form-label">${t('settingsQUICMTU')}</label>
                            <input class="form-input" type="number" min="1200" max="1452"
                              .value=${this._p2pQuicMtu} placeholder="1200"
                              @input=${(e: Event) => { this._p2pQuicMtu = (e.target as HTMLInputElement).value; }}>
                          </div>
                          <div class="form-group">
                            <label class="form-label">${t('settingsQUICBatch')}</label>
                            <input class="form-input" type="number" min="1" max="65536"
                              .value=${this._p2pQuicBatch} placeholder="32768"
                              @input=${(e: Event) => { this._p2pQuicBatch = (e.target as HTMLInputElement).value; }}>
                          </div>
                          <div class="form-group">
                            <label class="form-label">${t('settingsQUICRelayFlush')}</label>
                            <input class="form-input" .value=${this._p2pQuicRelayFlush}
                              placeholder="200µs"
                              @input=${(e: Event) => { this._p2pQuicRelayFlush = (e.target as HTMLInputElement).value; }}>
                          </div>
                          <div class="form-group">
                            <label class="form-label">${t('settingsQUICKeepAlive')}</label>
                            <input class="form-input" .value=${this._p2pQuicKeepAlive}
                              placeholder="5s"
                              @input=${(e: Event) => { this._p2pQuicKeepAlive = (e.target as HTMLInputElement).value; }}>
                          </div>
                          <div class="form-group">
                            <label class="form-label">${t('settingsQUICIdle')}</label>
                            <input class="form-input" .value=${this._p2pQuicIdle}
                              placeholder="15s"
                              @input=${(e: Event) => { this._p2pQuicIdle = (e.target as HTMLInputElement).value; }}>
                          </div>
                          <div class="form-group">
                            <label class="form-label">${t('settingsQUICHandshake')}</label>
                            <input class="form-input" .value=${this._p2pQuicHandshake}
                              placeholder="10s"
                              @input=${(e: Event) => { this._p2pQuicHandshake = (e.target as HTMLInputElement).value; }}>
                          </div>
                        `}
                  </div>`
                : nothing}

              <button class="save-btn" ?disabled=${this._saving} @click=${this._saveSettings}>
                ${icon('check')} ${t('btnSave')}
              </button>
            </div>
          </div>
        </div>

        <!-- Diagnostics -->
        <div class="section">
          <div class="section-title">${t('doctorTitle')}</div>
          <div class="card">
            <div class="card-padded">
              <p class="hint" style="margin-top:0;">${t('doctorDesc')}</p>
              <div style="display:flex;align-items:center;gap:8px;margin-top:8px;">
                <button class="save-btn" style="width:auto;padding:6px 16px;margin:0;"
                  ?disabled=${this._doctorLoading} @click=${this._runDoctor}>
                  ${this._doctorLoading ? t('doctorRunning') : t('doctorRun')}
                </button>
                ${this._doctor
                  ? html`<button class="copy-btn-mini" style="border:1px solid var(--border);padding:6px;"
                      title="${t('btnCopy')}" @click=${this._copyDoctor}>
                      ${icon('copy')}
                    </button>`
                  : nothing}
              </div>
              ${this._doctor ? html`<pre class="doctor-output">${this._doctor}</pre>` : nothing}
            </div>
            <!-- The host's own event history sits with the diagnostics: both
                 answer "what happened", and neither is a setting. -->
            <div class="selector-row" @click=${() => this._navigate('/settings/events')}>
              <span class="selector-label">${t('eventsGlobalTitle')}</span>
              <span class="selector-value">${icon('chevron-right')}</span>
            </div>
          </div>
        </div>

        <!-- Inspector -->
        <div class="section">
          <div class="section-title">🔍 Inspector</div>
          <div class="card">
            <div class="card-padded">
              <p style="font-size:var(--font-sm);color:var(--text-muted);margin-bottom:12px;">
                ${t('inspectorSettingsDesc')}
              </p>
              <div class="form-group">
                <label class="form-label">${t('inspectorSettingsLabel')}</label>
                <input class="form-input" .value=${this._inspectorUrl}
                  placeholder=${t('inspectorUrlPlaceholder')}
                  @input=${(e: Event) => this._onInspectorUrlChange((e.target as HTMLInputElement).value)}
                  @blur=${() => this._saveInspectorUrl()}>
                <p class="hint">${t('inspectorSettingsHint')}</p>
              </div>
              <div style="display:flex;align-items:center;justify-content:space-between;font-size:var(--font-sm);padding-top:8px;">
                <span style="display:flex;align-items:center;gap:6px;color:var(--text-muted);">
                  <span style="width:8px;height:8px;border-radius:50%;background:${this._inspectorTested ? (this._inspectorConnected ? 'var(--green)' : 'var(--red)') : 'var(--text-muted)'};display:inline-block;"></span>
                  ${this._inspectorTested ? (this._inspectorConnected ? t('inspectorConnected') : t('inspectorUnreachable')) : t('inspectorUntested')}
                </span>
                <button class="save-btn" style="width:auto;padding:6px 16px;margin:0;"
                  @click=${() => this._checkLiveness()}>
                  ${t('inspectorTest')}
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Preferences -->
        <div class="section">
          <div class="section-title">${t('settingsPreferences')}</div>
          <div class="card">
            <div class="selector-row" @click=${() => this._setLang(
              this._cycleOption(this._lang, LANG_OPTIONS.map(o => o.value))
            )}>
              <span class="selector-label">${t('settingsLanguage')}</span>
              <span class="selector-value">
                ${t(LANG_OPTIONS.find(o => o.value === this._lang)?.labelKey ?? 'settingsLangEn')}
                ${icon('chevron-right')}
              </span>
            </div>
            <div class="selector-row" @click=${() => this._setTheme(
              this._cycleOption(this._theme, THEME_OPTIONS.map(o => o.value))
            )}>
              <span class="selector-label">${t('settingsTheme')}</span>
              <span class="selector-value">
                ${t(THEME_OPTIONS.find(o => o.value === this._theme)?.labelKey ?? 'settingsThemeSystem')}
                ${icon('chevron-right')}
              </span>
            </div>
            <div class="selector-row" @click=${() => this._setInterval(
              this._cycleOption(this._statsInterval, INTERVAL_OPTIONS.map(o => o.value))
            )}>
              <span class="selector-label">${t('settingsStatsInterval')}</span>
              <span class="selector-value">
                ${t(INTERVAL_OPTIONS.find(o => o.value === this._statsInterval)?.labelKey ?? 'settingsInterval1s')}
                ${icon('chevron-right')}
              </span>
            </div>
          </div>
        </div>

        ${this._qrKey
          ? html`
            <div class="dialog-overlay" @click=${() => { this._qrKey = ''; }}>
              <div class="dialog-box" @click=${(e: Event) => e.stopPropagation()}>
                <div class="dialog-title">${t('qrCode')}</div>
                <div class="qr-body">
                  <canvas id="qrCanvas"></canvas>
                  <div class="qr-text">${this._qrKey}</div>
                </div>
                <div class="dialog-actions">
                  <button class="dialog-btn cancel" @click=${() => { this._qrKey = ''; }}>
                    ${t('btnClose')}
                  </button>
                </div>
              </div>
            </div>
          `
          : nothing}

        ${this._showResetKeyDialog
          ? html`
            <div class="dialog-overlay"
              @click=${() => { if (!this._resettingKey) this._showResetKeyDialog = false; }}>
              <div class="dialog-box" @click=${(e: Event) => e.stopPropagation()}>
                <div class="dialog-title">${t('p2pKeyResetTitle')}</div>
                <div class="dialog-message">${t('p2pKeyResetWarning')}</div>
                <div class="dialog-actions">
                  <button class="dialog-btn cancel" ?disabled=${this._resettingKey}
                    @click=${() => { this._showResetKeyDialog = false; }}>
                    ${t('btnCancel')}
                  </button>
                  <button class="dialog-btn danger" ?disabled=${this._resettingKey}
                    @click=${() => this._resetP2PKey()}>
                    ${this._resettingKey ? t('p2pKeyResetting') : t('btnReset')}
                  </button>
                </div>
              </div>
            </div>
          `
          : nothing}

        ${this._snackbar ? html`<div class="toast">${this._snackbar}</div>` : ''}
      </app-scaffold>
    `;
  }
}
