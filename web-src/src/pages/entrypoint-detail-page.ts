import { LitElement, html, css, nothing } from 'lit';
import type { PropertyValues } from 'lit';
import { customElement, property, state } from 'lit/decorators.js';
import { t } from '../i18n/i18n';
import { icon } from '../utils/icons';
import { typeIcon } from '../utils/type-icons';
import { transportStyle } from '../utils/transport';
import { armVpn, tunDeviceHolder } from '../utils/vpn';
import { getEntrypoints, refresh, remove, start, stop, subscribe, resetStats, switchEntrypointRuleGroup } from '../store/entrypoint-store';
import { setItemStats } from '../store/stats-store';
import { copyToClipboard } from '../utils/clipboard';
import { formatBytes, formatRate, formatNumber, formatTimestamp, formatClockTime, maskKey } from '../utils/format';
import { requestDestinationLabel } from '../utils/entrypoint-request';
import { GoBackend } from '../api/backend';
import type { Entrypoint, EntrypointType, EntrypointRequest, WisperEvent } from '../api/types';
import '../components/app-scaffold';

type PageMode = 'view' | 'edit' | 'create';

interface RuleGroupDraft {
  name: string;
  rules: string;
}

const DEFAULT_RULE_GROUP = 'default';

@customElement('entrypoint-detail-page')
export class EntrypointDetailPage extends LitElement {
  @property() entrypointType: EntrypointType = 'tcp';
  @property() entrypointId = '';

  /** The poll that keeps the page's snapshot current, or 0 when the page is
   *  not connected. The store notifies only on an explicit mutation, so without
   *  this the page is a still image: the banner below and the hint line both
   *  read the event history, and a recovery recorded while the page was open
   *  never reached it — an accusation of a silent hub outlived the silence and
   *  stayed on screen until the app was killed. */
  private _poll = 0;
  private _requestBackend = new GoBackend();
  private _latestRequestFor = '';

  // ── State ────────────────────────────────────────────────────────────

  @state() private mode: PageMode = 'view';
  @state() private _entrypoint: Entrypoint | null = null;
  @state() private _latestRequest: EntrypointRequest | null = null;
  @state() private _saving = false;
  @state() private _snackbar = '';
  @state() private _showDeleteDialog = false;
  @state() private _showResetDialog = false;
  private _resetKind = '';

  // Form fields
  @state() private _name = '';
  @state() private _endpoint = '';
  @state() private _tunnelId = '';
  @state() private _peer = '';
  @state() private _showPeer = false;
  /** A tungo split's exit: true rides a p2p peer tunnel, false dials the relay
   *  server below directly. The two are mutually exclusive, so the form shows
   *  one set of fields at a time. Off by default for a new split; a saved peer
   *  turns it on when the object is loaded. tun and p2p entrypoints are always
   *  on and show no switch. */
  @state() private _p2p = false;
  /** Whether the transport's ⓘ detail is open. */
  @state() private _showTransportDetail = false;
  /** The entrypoint _populateForm last ran for. The form is repopulated on every
   *  poll, so only a *different* entrypoint may close the transport detail. */
  private _formId = '';
  /** A p2p entrypoint's inner protocol: 'tcp' (default) or 'udp'. */
  @state() private _protocol = 'tcp';
  /** A udp p2p entrypoint's listener keepalive: hold a client's session
   *  (and so its tunnel) between datagrams instead of per-datagram dials. */
  @state() private _keepalive = true;

  // tun peer fields: this node's own device (see tunPeerHint)
  @state() private _net = '';
  @state() private _mtu = 0;
  @state() private _deviceName = '';
  @state() private _routes = '';
  @state() private _dns = '';
  /** A tungo entrypoint's split rule groups, as the form holds them: each
   *  group's rules are one destination per line. Converted to API arrays on
   *  save and back on load. */
  @state() private _ruleGroups: RuleGroupDraft[] = [{ name: DEFAULT_RULE_GROUP, rules: '' }];
  @state() private _ruleGroupIndex = 0;
  @state() private _activeRuleGroup = DEFAULT_RULE_GROUP;
  @state() private _switchingRuleGroup = '';
  /** A tungo split's UDP sniffing switch; on by default. */
  @state() private _udp = true;
  @state() private _rulesSearch = '';
  @state() private _newRule = '';
  @state() private _rulesEditorOpen = false;
  @state() private _rulesDraft = '';
  private _rulesEditorTrigger: HTMLElement | null = null;
  // LAN sharing: the subnets of this node's own LAN that the hub may approve
  // for its peers (empty disables), and the backend that runs them — the
  // spoke's half of the hub's share_lan. Same fields, same defaults.
  @state() private _shareLAN = '';
  @state() private _shareMode = 'auto';
  /** Opt-in mesh data path; the hub link remains the fallback. */
  @state() private _direct = false;
  /** A tungo entrypoint's direct exit: the relay server dialled when no peer is
   *  configured. The password is write-only; `_upstreamHasPassword` says one is
   *  stored, and an empty box means "keep it". */
  @state() private _upstreamAddr = '';
  @state() private _upstreamTransport = 'tcp';
  @state() private _upstreamServerName = '';
  @state() private _upstreamInsecure = false;
  @state() private _upstreamPath = '';
  @state() private _upstreamUsername = '';
  @state() private _upstreamPassword = '';
  @state() private _upstreamHasPassword = false;
  /** Whether the upstream's advanced fields are open. */
  @state() private _upstreamAdvancedOpen = false;

  private _unsubs: (() => void)[] = [];

  // ── Lifecycle ────────────────────────────────────────────────────────

  connectedCallback() {
    super.connectedCallback();
    this._load();

    // Re-read the entrypoint on a timer: everything this page draws — status,
    // banner, hint line, counters — comes from one snapshot taken above, and
    // the backend's verdicts arrive without asking. 5s is the stats cadence
    // the phone's own API already runs at, so the page costs no extra polling
    // beyond what the device does for itself.
    this._poll = window.setInterval(() => {
      void refresh();
    }, 5000);

    this._unsubs.push(
      subscribe(() => {
        this._load();
        this.requestUpdate();
      }),
    );
  }

  disconnectedCallback() {
    window.clearInterval(this._poll);
    this._poll = 0;
    this._setRulesBackgroundInert(false);
    super.disconnectedCallback();
    for (const fn of this._unsubs) fn();
    this._unsubs = [];
  }

  protected updated(changed: PropertyValues) {
    if (!changed.has('_rulesEditorOpen')) return;
    this._setRulesBackgroundInert(this._rulesEditorOpen);
    if (this._rulesEditorOpen) {
      this.renderRoot.querySelector<HTMLTextAreaElement>('.rules-bulk-textarea')?.focus();
    } else {
      this._rulesEditorTrigger?.focus();
      this._rulesEditorTrigger = null;
    }
  }

  private _load() {
    const id = this.entrypointId;
    const isEdit = window.location.search.includes('edit');

    if (id === 'new' || !id) {
      if (this.mode === 'create') return;
      this.mode = 'create';
      this._entrypoint = null;
      this._latestRequest = null;
      this._latestRequestFor = '';
      this._resetForm();
      return;
    }

    if (this.mode === 'edit' && this._entrypoint?.id === id) return;

    const existing = getEntrypoints().find(e => e.id === id);
    if (existing) {
      this._entrypoint = existing;
      this._loadLatestRequest(existing);
      if (isEdit) {
        this.mode = 'edit';
        this._populateForm(existing);
      } else {
        if (this.mode !== 'edit' || this._entrypoint?.id !== id) {
          this.mode = 'view';
          this._populateForm(existing);
        }
      }
    }
  }

  private _loadLatestRequest(ep: Entrypoint) {
    if (this.entrypointType !== 'tungo' || this._latestRequestFor === ep.id) return;
    this._latestRequestFor = ep.id;
    this._latestRequest = null;
    void this._requestBackend.getEntrypointRequests(ep.id, 1)
      .then(body => {
        if (this._latestRequestFor !== ep.id) return;
        this._latestRequest = body.requests?.[0] ?? null;
      })
      .catch(() => {
        if (this._latestRequestFor === ep.id) this._latestRequest = null;
      });
  }

  private _resetForm() {
    this._name = '';
    this._endpoint = '';
    this._tunnelId = '';
    this._peer = '';
    this._p2p = false;
    this._formId = '';
    this._showTransportDetail = false;
    this._protocol = 'tcp';
    this._keepalive = true;
    this._net = '';
    this._mtu = 0;
    this._deviceName = '';
    this._routes = '';
    this._dns = '';
    this._ruleGroups = [{ name: DEFAULT_RULE_GROUP, rules: '' }];
    this._ruleGroupIndex = 0;
    this._activeRuleGroup = DEFAULT_RULE_GROUP;
    this._switchingRuleGroup = '';
    this._udp = true;
    this._rulesSearch = '';
    this._newRule = '';
    this._upstreamAddr = '';
    this._upstreamTransport = 'tcp';
    this._upstreamServerName = '';
    this._upstreamInsecure = false;
    this._upstreamPath = '';
    this._upstreamUsername = '';
    this._upstreamPassword = '';
    this._upstreamHasPassword = false;
    this._upstreamAdvancedOpen = false;
    this._rulesEditorOpen = false;
    this._rulesDraft = '';
    this._rulesEditorTrigger = null;
    this._shareLAN = '';
    this._shareMode = 'auto';
    this._direct = false;
  }

  /** Whether this entrypoint rides a p2p peer. Only a tungo split can choose;
   *  a tun hub and a p2p entrypoint always dial a peer key. */
  private get _wantP2P(): boolean {
    return this.entrypointType !== 'tungo' || this._p2p;
  }

  private _toggleP2P() {
    this._p2p = !this._p2p;
  }

  private _populateForm(ep: Entrypoint) {
    this._name = ep.name;
    this._endpoint = ep.entrypoint;
    this._tunnelId = ep.id ?? '';
    this._peer = ep.options?.peer ?? '';
    this._p2p = this.entrypointType === 'tun' ? true : !!this._peer;
    if (this._formId !== ep.id) {
      this._formId = ep.id ?? '';
      this._showTransportDetail = false;
    }
    this._protocol = ep.options?.protocol === 'udp' ? 'udp' : 'tcp';
    this._keepalive = ep.options?.keepalive ?? true;
    this._net = ep.options?.net ?? '';
    this._mtu = ep.options?.mtu ?? 0;
    this._deviceName = ep.options?.device_name ?? '';
    this._routes = ep.options?.routes ?? '';
    this._dns = ep.options?.dns ?? '';
    const groups: RuleGroupDraft[] = ep.options?.rule_groups?.length
      ? ep.options.rule_groups.map(group => ({
          name: group.name,
          rules: (group.rules ?? []).join('\n'),
        }))
      : [{ name: DEFAULT_RULE_GROUP, rules: (ep.options?.rules ?? []).join('\n') }];
    this._ruleGroups = groups;
    const active = ep.options?.active_rule_group || groups[0].name;
    this._activeRuleGroup = groups.some(group => group.name === active) ? active : groups[0].name;
    const activeIndex = groups.findIndex(group => group.name === this._activeRuleGroup);
    this._ruleGroupIndex = activeIndex >= 0 ? activeIndex : 0;
    this._udp = ep.options?.udp !== false;
    this._shareLAN = ep.options?.share_lan ?? '';
    this._shareMode = ep.options?.share_mode || 'auto';
    this._direct = ep.options?.direct === true;
    const up = ep.options?.upstream;
    this._upstreamAddr = up?.addr ?? '';
    this._upstreamTransport = up?.transport || 'tcp';
    this._upstreamServerName = up?.server_name ?? '';
    this._upstreamInsecure = up?.insecure === true;
    this._upstreamPath = up?.path ?? '';
    this._upstreamUsername = up?.username ?? '';
    this._upstreamHasPassword = up?.has_password === true;
    // The secret itself never comes back: only whether one is stored.
    this._upstreamPassword = '';
  }

  // ── Split rules ──────────────────────────────────────────────────────

  private get _rules(): string {
    return this._ruleGroups[this._ruleGroupIndex]?.rules ?? '';
  }

  private set _rules(value: string) {
    const index = this._ruleGroupIndex;
    if (!this._ruleGroups[index]) return;
    this._ruleGroups = this._ruleGroups.map((group, i) =>
      i === index ? { ...group, rules: value } : group,
    );
  }

  private _ruleLines(): { line: number; value: string }[] {
    return this._rules
      .split('\n')
      .map((value, line) => ({ line, value: value.trim() }))
      .filter((rule) => rule.value !== '');
  }

  private _ruleCountLabel(value = this._rules): string {
    const n = value.split('\n').map((rule) => rule.trim()).filter(Boolean).length;
    return n ? t('rulesCount', { n }) : t('rulesEmptyDirect');
  }

  private _matchingRules(): { line: number; value: string }[] {
    const query = this._rulesSearch.trim().toLocaleLowerCase();
    if (!query) return [];
    return this._ruleLines()
      .filter((rule) => rule.value.toLocaleLowerCase().includes(query))
      .slice(0, 50);
  }

  private _removeRule(line: number) {
    const lines = this._rules.split('\n');
    lines.splice(line, 1);
    this._rules = lines.join('\n');
  }

  private _addRule() {
    const value = this._newRule.trim();
    if (!value || this._ruleLines().some((rule) => rule.value === value)) {
      this._newRule = '';
      return;
    }
    const base = this._rules.trimEnd();
    this._rules = base ? `${base}\n${value}` : value;
    this._newRule = '';
  }

  private _openRulesEditor(event: Event) {
    this._rulesEditorTrigger = event.currentTarget as HTMLElement;
    this._rulesDraft = this._rules;
    this._rulesEditorOpen = true;
  }

  private _closeRulesEditor(commit: boolean) {
    if (commit) this._rules = this._rulesDraft;
    this._rulesEditorOpen = false;
  }

  private _selectRuleGroup(index: number) {
    if (index < 0 || index >= this._ruleGroups.length) return;
    this._ruleGroupIndex = index;
    this._rulesSearch = '';
    this._newRule = '';
  }

  private _newRuleGroupName(): string {
    const names = new Set(this._ruleGroups.map(group => group.name.trim()));
    let n = this._ruleGroups.length + 1;
    let name = t('ruleGroupNewName', { n });
    while (names.has(name)) {
      n += 1;
      name = t('ruleGroupNewName', { n });
    }
    return name;
  }

  private _addRuleGroup() {
    this._ruleGroups = [...this._ruleGroups, { name: this._newRuleGroupName(), rules: '' }];
    this._ruleGroupIndex = this._ruleGroups.length - 1;
    this._rulesSearch = '';
    this._newRule = '';
  }

  private _renameRuleGroup(index: number, name: string) {
    if (index < 0 || index >= this._ruleGroups.length) return;
    const previous = this._ruleGroups[index].name;
    this._ruleGroups = this._ruleGroups.map((group, i) =>
      i === index ? { ...group, name } : group,
    );
    if (this._activeRuleGroup === previous) this._activeRuleGroup = name;
  }

  private _deleteRuleGroup(index: number) {
    if (this._ruleGroups.length <= 1 || index < 0 || index >= this._ruleGroups.length) return;
    const removed = this._ruleGroups[index];
    const groups = this._ruleGroups.filter((_, i) => i !== index);
    this._ruleGroups = groups;
    if (this._activeRuleGroup === removed.name) {
      this._activeRuleGroup = groups[Math.min(index, groups.length - 1)].name;
    }
    this._ruleGroupIndex = Math.min(index, groups.length - 1);
    this._rulesSearch = '';
    this._newRule = '';
  }

  private _ruleGroupIsActive(index: number): boolean {
    return this._ruleGroups[index]?.name.trim() === this._activeRuleGroup.trim();
  }

  private _setActiveRuleGroup(index: number) {
    const name = this._ruleGroups[index]?.name.trim() ?? '';
    if (!name) return;
    this._activeRuleGroup = name;
  }

  private async _switchRuleGroup(name: string) {
    const ep = this._entrypoint;
    if (!ep || !name || this._switchingRuleGroup) return;
    if (ep.options?.active_rule_group === name) return;
    this._switchingRuleGroup = name;
    try {
      const updated = await switchEntrypointRuleGroup(ep.id, name);
      if (this._entrypoint?.id === ep.id) {
        this._entrypoint = updated;
        this._populateForm(updated);
      }
    } catch (e: unknown) {
      const message = e instanceof Error ? e.message : '';
      this._showSnackbar(`${t('saveFailed')}${message ? ': ' + message : ''}`);
    } finally {
      if (this._entrypoint?.id === ep.id) this._switchingRuleGroup = '';
    }
  }

  private _setRulesBackgroundInert(inert: boolean) {
    this.renderRoot.querySelector('app-scaffold')?.toggleAttribute('inert', inert);
  }

  private _handleRulesEditorKeydown(event: KeyboardEvent) {
    if (event.key === 'Escape') {
      event.preventDefault();
      this._closeRulesEditor(false);
      return;
    }
    if (event.key !== 'Tab') return;

    const panel = this.renderRoot.querySelector<HTMLElement>('.rules-editor-panel');
    if (!panel) return;
    const focusable = Array.from(
      panel.querySelectorAll<HTMLElement>(
        'textarea:not([disabled]), input:not([disabled]), button:not([disabled]), [tabindex]:not([tabindex="-1"])',
      ),
    );
    if (!focusable.length) return;

    const active = (panel.getRootNode() as ShadowRoot).activeElement;
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (event.shiftKey && active === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && active === last) {
      event.preventDefault();
      first.focus();
    }
  }

  /** _renderTransport is the peer's path: one word, plus a tappable ⓘ whose
   *  detail says what the word means for the connection. The badge's reason
   *  also lives in its tooltip — but a phone has no hover, so without the tap a
   *  grey 中继 reads as "not connected" rather than "connected, on the relay".
   *  A single-peer entrypoint also reports the round-trip time measured over
   *  that path, drawn beside the badge the same way a peer row draws it.
   *
   *  A stopped endpoint draws no row at all: it has no session and no path, and
   *  the shared host outlives its Close by the teardown grace — so the word the
   *  last run ended on would otherwise sit under a "stopped" banner for that
   *  whole window, describing a session the operator just switched off. */
  private _renderTransport(ep: Entrypoint) {
    if (ep.status !== 'running') return nothing;
    const st = transportStyle(ep.peer_transport);
    if (!st) return nothing;
    return html`
      <div class="info-row">
        <span class="info-label">${t('p2pTransport')}</span>
        <span class="info-value text transport-value">
          <span class="peer-badge ${st.tone}" title=${st.hint}>
            ${icon(st.icon)}<span>${st.label}</span>
          </span>
          ${(ep.peer_rtt_live ?? ep.peer_kcp_live) && (ep.peer_rtt_ms ?? 0) > 0
            ? html`<span class="peer-rtt" title="${t('peersRTTHint')} · ${ep.peer_transport ?? ''}">${ep.peer_rtt_ms}ms</span>`
            : nothing}
          <button class="detail-btn" title=${t('p2pTransportDetail')}
            aria-label=${t('p2pTransportDetail')} aria-expanded=${this._showTransportDetail ? 'true' : 'false'}
            @click=${() => { this._showTransportDetail = !this._showTransportDetail; }}>
            ${icon('info')}
          </button>
        </span>
      </div>
      ${this._showTransportDetail
        ? html`
          <div class="info-row detail-row">
            <span class="info-label"></span>
            <span class="info-value text detail-text">
              ${st.lead}${st.why ? ` · ${st.why}` : ` · ${t('p2pTransportHint')}`}
            </span>
          </div>
          <!-- The round trip behind the inline number, in full. QUIC reports
               only the RTT; the KCP-only retransmit timeout and variance stay
               with a live KCP session so QUIC is not shown a false zero. -->
          ${(ep.peer_rtt_live ?? ep.peer_kcp_live) && (ep.peer_rtt_ms ?? 0) > 0
            ? html`
              <div class="info-row detail-row">
                <span class="info-label">${t('peersDiagRTT')}</span>
                <span class="info-value text detail-text">${ep.peer_rtt_ms}ms</span>
              </div>
            `
            : nothing}
          ${ep.peer_kcp_live
            ? html`
              <div class="info-row detail-row">
                <span class="info-label">${t('peersDiagRTO')}</span>
                <span class="info-value text detail-text">${ep.peer_rto_ms ?? 0}ms</span>
              </div>
              <div class="info-row detail-row">
                <span class="info-label">${t('peersDiagRTTVar')}</span>
                <span class="info-value text detail-text">${ep.peer_rttvar_ms ?? 0}ms</span>
              </div>
            `
            : nothing}
        `
        : nothing}
    `;
  }

  private _navigate(path: string) {
    window.history.pushState({}, '', path);
    window.dispatchEvent(new PopStateEvent('popstate'));
  }

  /** The history card's teaser line: the newest event's message, with its
   *  coalesced repeat count appended (×N) when the run repeated; the hint when
   *  there is no history. */
  private _latestEventLine(events?: WisperEvent[]): string {
    const e = (events ?? [])[0];
    if (!e) return t('eventsEntryDesc');
    const n = e.count || 1;
    return n > 1 ? `${e.message} ×${n}` : e.message;
  }

  private _latestRequestLine(): string {
    const request = this._latestRequest;
    if (!request) return t('requestsEntryDesc');
    return t('requestsEntryLatest', {
      time: formatClockTime(Date.parse(request.time)),
      destination: requestDestinationLabel(request),
      route: request.tunneled ? t('requestsTunnel') : t('requestsDirect'),
    });
  }

  /** Whether the hub is currently not returning traffic: the newest liveness
   *  verdict in the history. A warn with no later recovery means the stall is
   *  still on; anything else (or nothing) means it is not. The markers are
   *  substrings of the backend's constant messages (see msgLivenessNoReflow /
   *  msgLivenessRecovered in wisper/runner/task/hub_liveness.go), so a
   *  coalesced ×N suffix never matters — the count rides separately. */
  private _hubNoReflow(events?: WisperEvent[]): boolean {
    for (const e of events ?? []) {
      if (e.message.includes('uplink without downlink')) return true;
      if (e.message.includes('downlink recovered')) return false;
    }
    return false;
  }

  private _enterEdit() {
    if (this._entrypoint) {
      this._populateForm(this._entrypoint);
      this.mode = 'edit';
    }
  }

  /** Back steps out of the editor before it leaves the page: from edit mode it
   *  returns to this entrypoint's own page (whose URL carries no ?edit), and
   *  only the view — or a create, which has no page behind it — goes to the
   *  list. */
  private _handleBack() {
    if (this.mode === 'edit' && this.entrypointId) {
      this.mode = 'view';
      this._navigate(`/entrypoint/${this.entrypointType}/${this.entrypointId}`);
      return;
    }
    this._navigate('/');
  }

  private _showSnackbar(msg: string) {
    this._snackbar = msg;
    setTimeout(() => {
      this._snackbar = '';
      this.requestUpdate();
    }, 2500);
  }

  /** Whether this entrypoint owns a tun device — a tun spoke, or a tungo split
   *  that owns one for the same reason. Everything about creating, arming,
   *  editing and displaying that device is shared by the two; what differs is
   *  where the traffic goes, which is the tun hub's business (share fields) or
   *  the split list's. */
  private get _usesDevice(): boolean {
    return this.entrypointType === 'tun' || this.entrypointType === 'tungo';
  }

  private async _handleSave() {
    if (!this._name.trim()) {
      this._showSnackbar(t('requiredField'));
      return;
    }

    // Exactly one exit, chosen by the switch: a peer key, or the relay server
    // the direct form shows.
    if (this._wantP2P && !this._peer.trim()) {
      this._showSnackbar(`${t('entrypointPeerKey')}: ${t('requiredField')}`);
      return;
    }
    if (!this._wantP2P && !this._upstreamAddr.trim()) {
      this._showSnackbar(`${t('fieldUpstreamAddr')}: ${t('requiredField')}`);
      return;
    }

    // A device entrypoint's tun device must exist before it can be created, and
    // only the app can create it: arm the VPN with the form's values and wait
    // for it. Refused before the arm when another entrypoint holds the one
    // device — arming would take it away from the entrypoint using it.
    if (this._usesDevice) {
      const holder = tunDeviceHolder(this.entrypointId);
      if (holder) {
        this._showSnackbar(`${t('tunDeviceBusy')}: ${holder.name}`);
        return;
      }
      if (!(await armVpn(this._net.trim(), this._routes.trim(), this._mtu || 0, this._dns.trim()))) {
        this._showSnackbar(t('vpnNotReady'));
        return;
      }
    }

    this._saving = true;
    try {
      const body = {
        name: this._name.trim(),
        type: this.entrypointType,
        // A device entrypoint binds no local socket: its device address is the
        // net field below, and the endpoint is meaningless.
        endpoint: this._usesDevice ? '' : this._endpoint.trim(),
        id: this._tunnelId.trim() || undefined,
        // An omitted peer on a full PUT clears it, which is exactly what
        // switching to the direct form means.
        peer: this._wantP2P ? this._peer.trim() || undefined : undefined,
        protocol: this.entrypointType === 'p2p' ? this._protocol : undefined,
        // Only a p2p entrypoint over udp has a session to hold between
        // datagrams; a device entrypoint's is always on the wire (see the form's
        // note), so neither value is sent for it.
        keepalive:
          this.entrypointType === 'p2p' && this._protocol === 'udp'
            ? this._keepalive
            : undefined,
        net: this._usesDevice ? this._net.trim() || undefined : undefined,
        mtu: this._usesDevice ? this._mtu || undefined : undefined,
        device_name: this._usesDevice ? this._deviceName.trim() || undefined : undefined,
        routes: this._usesDevice ? this._routes.trim() || undefined : undefined,
        dns: this._usesDevice ? this._dns.trim() || undefined : undefined,
        // Only a spoke shares a LAN: the hub's own share fields live on the tun
        // tunnel, and nothing else reads these two.
        share_lan: this.entrypointType === 'tun' ? this._shareLAN.trim() || undefined : undefined,
        share_mode: this.entrypointType === 'tun' ? this._shareMode || undefined : undefined,
        // Only a tun spoke has a mesh path. Omitted on an edit would preserve
        // the old value, but the switch is explicit, so both states are sent.
        direct: this.entrypointType === 'tun' ? this._direct : undefined,
        // A tungo entrypoint's named split lists: one destination per line,
        // trimmed, blanks dropped. Sent on every save — empty rules are the
        // operator clearing a group (everything direct), not "keep the old".
        rule_groups:
          this.entrypointType === 'tungo'
            ? this._ruleGroups.map((group) => ({
                name: group.name.trim(),
                rules: group.rules
                  .split('\n')
                  .map((s) => s.trim())
                  .filter(Boolean),
              }))
            : undefined,
        active_rule_group:
          this.entrypointType === 'tungo'
            ? this._activeRuleGroup.trim() || this._ruleGroups[0]?.name.trim() || undefined
            : undefined,
        udp: this.entrypointType === 'tungo' ? this._udp : undefined,
        // The direct form's relay server. Omitted on the p2p path, which the
        // API reads as "drop the stored block": the two modes are exclusive.
        // The password is sent only when the operator typed one — the response
        // never echoes it, so omitting it means "keep".
        upstream:
          !this._wantP2P && this._upstreamAddr.trim()
            ? {
                addr: this._upstreamAddr.trim(),
                transport: this._upstreamTransport || 'tcp',
                server_name: this._upstreamServerName.trim() || undefined,
                insecure: this._upstreamInsecure || undefined,
                path: this._upstreamPath.trim() || undefined,
                username: this._upstreamUsername.trim() || undefined,
                password: this._upstreamPassword ? this._upstreamPassword : undefined,
              }
            : undefined,
      };

      if (this.mode === 'create') {
        await import('../store/entrypoint-store').then(m => m.create(body));
        this._showSnackbar(t('saved'));
        this._navigate('/');
      } else {
        await import('../store/entrypoint-store').then(m => m.update(this.entrypointId, body));
        this._showSnackbar(t('saved'));
        this.mode = 'view';
        await refresh();
      }
    } catch (e: unknown) {
      const msg = e instanceof Error ? e.message : '';
      this._showSnackbar(`${t('saveFailed')}${msg ? ': ' + msg : ''}`);
    }
    this._saving = false;
  }

  private async _handleDelete() {
    this._showDeleteDialog = false;
    try {
      await remove(this.entrypointId);
      this._showSnackbar(t('deleted'));
      this._navigate('/');
    } catch {
      this._showSnackbar(t('deleteFailed'));
    }
  }

  private async _handleStart() {
    // A device entrypoint's tun device must exist before it can start, and only
    // the app can create it. The form path arms on save, but a stopped
    // entrypoint started from here has no save in between — this is where it is
    // asked for, using the entrypoint's own stored values (not the form's).
    if (this._usesDevice) {
      const holder = tunDeviceHolder(this.entrypointId);
      if (holder) {
        this._showSnackbar(`${t('tunDeviceBusy')}: ${holder.name}`);
        return;
      }
      const o = this._entrypoint?.options;
      if (!(await armVpn(o?.net ?? '', o?.routes ?? '', o?.mtu ?? 0, o?.dns ?? ''))) {
        this._showSnackbar(t('vpnNotReady'));
        return;
      }
    }
    try {
      await start(this.entrypointId);
      this._showSnackbar(t('started'));
    } catch (e: unknown) {
      const msg = e instanceof Error ? e.message : '';
      this._showSnackbar(`${t('startFailed')}${msg ? ': ' + msg : ''}`);
    }
  }

  private async _handleStop() {
    try {
      await stop(this.entrypointId);
      this._showSnackbar(t('stopped'));
    } catch {
      this._showSnackbar(t('stopFailed'));
    }
  }

  private async _handleCopy(text: string) {
    await copyToClipboard(text);
    this._showSnackbar(t('copiedToClipboard'));
  }

  private _handleResetStats(kind: string) {
    this._resetKind = kind;
    this._showResetDialog = true;
  }

  private async _doResetStats() {
    this._showResetDialog = false;
    try {
      await resetStats(this.entrypointId, this._resetKind);
      // Immediately sync the stats cache from the refreshed entrypoint data.
      if (this._entrypoint) {
        setItemStats(this.entrypointId, this._entrypoint.stats);
      }
      this._showSnackbar(t('saved'));
    } catch {
      this._showSnackbar(t('saveFailed'));
    }
  }

  private _cycleOption<T>(current: T, options: T[]): T {
    const idx = options.indexOf(current);
    return options[(idx + 1) % options.length];
  }

  /** The sharing backends a spoke may pick, in cycle order. The same three the
   *  hub's form offers, so the two pages read alike. */
  private static readonly SHARE_MODES = ['auto', 'kernel', 'userspace'] as const;

  /** The backend word for the mode cycle: auto/kernel/userspace. */
  private _shareModeLabel(mode: string): string {
    switch (mode) {
      case 'kernel': return t('shareModeKernel');
      case 'userspace': return t('shareModeUserspace');
      default: return t('shareModeAuto');
    }
  }

  // ── Styles ───────────────────────────────────────────────────────────

  static styles = css`
    .back-btn {
      background: none; border: none; cursor: pointer;
      color: var(--text); padding: 4px; border-radius: var(--radius-sm);
      display: flex; align-items: center;
    }
    .back-btn:hover { background: var(--border-subtle); }

    /* A bare type glyph in the app bar: centre the SVG as a flex item rather
       than letting it sit on the text baseline. */
    .page-title {
      font-size: var(--font-md); font-weight: 600; flex: 1;
      display: flex; align-items: center; line-height: 1;
    }

    .appbar-btn {
      background: none; border: none; cursor: pointer;
      padding: 4px 8px; border-radius: var(--radius-sm);
      color: var(--text-secondary); font-size: var(--font-sm);
      display: flex; align-items: center; gap: 3px;
      font-family: inherit;
      transition: background var(--transition-fast);
    }
    .appbar-btn:hover { background: var(--border-subtle); }

    .pill-btn {
      padding: 5px 14px; border-radius: var(--radius-pill);
      border: none; cursor: pointer;
      font-size: var(--font-sm); font-weight: 500; font-family: inherit;
      transition: opacity var(--transition-fast);
      display: inline-flex;
      align-items: center;
      gap: 4px;
    }
    .pill-btn.primary { background: var(--accent); color: var(--accent-fg); }
    .pill-btn.danger { background: var(--red); color: #fff; }
    .pill-btn svg { width: 14px; height: 14px; }
    .pill-btn:hover { opacity: 0.85; }
    .pill-btn.appbar-action { margin-left: auto; }

    .section { padding: 16px; }

    .status-banner {
      display: flex; align-items: center; gap: 8px;
      padding: 10px 16px; margin: 0 16px;
      border-radius: var(--radius-md); font-size: var(--font-sm); font-weight: 500;
    }
    .status-banner.running {
      background: var(--green-bg); color: var(--green-text);
      border: 1px solid var(--green-border);
    }
    .status-banner.stopped {
      background: var(--border-subtle); color: var(--text-muted);
    }
    .status-banner.error {
      background: var(--red-bg); color: var(--red-text);
      border: 1px solid var(--red-border);
    }
    /* Running yet one-way (see the degraded banner below the status): amber,
       not red — the entrypoint itself is healthy, it is the far side that is
       not returning traffic. */
    .status-banner.degraded {
      margin-top: 8px; cursor: pointer;
      background: color-mix(in srgb, var(--amber) 12%, transparent);
      color: var(--amber);
      border: 1px solid color-mix(in srgb, var(--amber) 45%, transparent);
    }
    .degraded-hint {
      font-weight: 400; font-size: var(--font-xs); line-height: 1.5;
      opacity: 0.9; margin-top: 2px;
    }

    .status-dot-mini {
      width: 6px; height: 6px; border-radius: 50%; background: currentColor;
    }
    .status-spacer { flex: 1; }

    .card {
      background: var(--surface);
      border-radius: var(--radius-lg);
      border: 1px solid var(--border-subtle);
      overflow: hidden;
    }

    .entry-card {
      min-height: 44px; display: flex; align-items: center; gap: 12px; padding: 14px 16px;
      background: var(--surface); border: 1px solid var(--border-subtle);
      border-radius: var(--radius-lg); color: inherit; text-decoration: none; cursor: pointer;
    }
    .entry-card:hover { background: var(--border-subtle); }
    .entry-card:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
    .entry-icon { display: inline-flex; color: var(--accent); flex: none; }
    .entry-copy { flex: 1; min-width: 0; }
    .entry-title { display: block; font-size: var(--font-sm); font-weight: 600; color: var(--text); }
    .entry-desc {
      display: block; margin-top: 2px; font-size: var(--font-sm); color: var(--text-muted);
      overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
    }
    .entry-chevron { display: inline-flex; color: var(--text-muted); flex: none; }
    .entry-chevron svg { width: 16px; height: 16px; }

    .info-row {
      display: flex; align-items: center;
      padding: 10px 14px;
      border-bottom: 1px solid var(--border-subtle);
      gap: 16px;
    }
    .info-row:last-child { border-bottom: none; }

    /* Where a p2p entrypoint's peer traffic goes now. Same look as the peers page. */
    .peer-badge {
      display: inline-flex;
      align-items: center;
      gap: 3px;
      padding: 1px 8px;
      border-radius: var(--radius-pill);
      background: var(--border-subtle);
      color: var(--text-muted);
      font-family: inherit;
      font-size: var(--font-sm);
    }
    .peer-badge svg {
      width: 12px;
      height: 12px;
    }
    .peer-badge.direct {
      color: var(--green-text);
      background: var(--green-bg);
    }
    .peer-badge.info {
      color: var(--info);
      background: var(--info-bg);
    }
    .peer-badge.warn {
      color: var(--amber);
    }

    /* The peer's measured round-trip time, beside the badge it was measured
       over: quiet, small — the same look the peer rows use. */
    .peer-rtt {
      font-size: var(--font-xs);
      color: var(--text-muted);
    }

    /* The badge and its ⓘ on one centered line. */
    .transport-value { display: flex; align-items: center; gap: 6px; }

    /* The badge's ⓘ: what the word means for the connection, shown on tap
       because a phone has no hover for the badge's own tooltip. */
    .detail-btn {
      background: none; border: none; cursor: pointer;
      padding: 2px; color: var(--text-muted);
      display: inline-flex; border-radius: 3px;
    }
    .detail-btn:hover { background: var(--border-subtle); color: var(--text); }
    .detail-btn svg { width: 14px; height: 14px; }
    .detail-row { padding-top: 0; border-bottom: none; }
    .detail-text { color: var(--text-muted); font-size: var(--font-xs); line-height: 1.5; }

    .info-label {
      font-size: var(--font-sm); font-weight: 600; color: var(--text-muted);
      text-transform: uppercase; letter-spacing: 0.5px;
      width: 80px; flex-shrink: 0;
    }
    .info-value {
      font-size: var(--font-md); color: var(--text);
      font-family: 'SF Mono', 'Fira Code', 'Consolas', monospace;
      flex: 1; word-break: break-all;
    }
    .info-value.text {
      font-family: inherit; font-size: var(--font-md);
    }
    /* A hidden key stays one line however long it is (a masked key is as long as
       the key, which is three lines on a phone); revealed, it wraps in full.
       min-width:0 is what lets the flex item shrink enough to ellipsize. */
    .info-value.masked {
      white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
      min-width: 0;
    }
    .info-value.uuid {
      font-size: var(--font-sm);
    }

    .copy-btn-mini {
      background: none; border: none; cursor: pointer;
      padding: 2px; color: var(--text-muted); display: flex;
      border-radius: 3px;
    }
    .copy-btn-mini:hover { background: var(--border-subtle); color: var(--text); }

    .p2p-hint {
      font-size: var(--font-xs);
      color: var(--text-muted);
      line-height: 1.5;
      padding: 0 14px 10px;
    }
    /* A hint inside a field group is that field's caption: it hugs the input
       above it, and the group's own margin supplies the gap to the next field.
       The 10px bottom padding above is for standalone hints (the leading block),
       which have no group margin under them — leaving it on captions added 10px
       to every second field, so the form read 14/24/14 rather than evenly. */
    .form-group > .p2p-hint {
      padding: 4px 14px 0;
    }

    /* Same as the tun hub form's, which is the only other place a privilege
       hint is shown: a warning that is not yet an error (the user may be root,
       or in a container with CAP_NET_ADMIN), so red rather than anything
       heavier. Identical rule on both pages on purpose. */
    .p2p-hint.warn {
      color: var(--red);
    }

    /* ── Option rows (protocol, keepalive) ── */
    .switch-row {
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: 8px 0;
      border-bottom: 1px solid var(--border-subtle);
      cursor: pointer;
    }
    .switch-label {
      font-size: var(--font-sm);
      color: var(--text);
    }
    .protocol-value {
      font-size: var(--font-sm);
      color: var(--text-muted);
      display: flex;
      align-items: center;
      gap: 4px;
    }
    .switch {
      width: 40px;
      height: 22px;
      border-radius: 11px;
      background: var(--border);
      position: relative;
      cursor: pointer;
      transition: background var(--transition-fast);
      flex-shrink: 0;
    }
    .switch.on {
      background: var(--accent);
    }
    .switch-knob {
      width: 18px;
      height: 18px;
      border-radius: 50%;
      background: #fff;
      position: absolute;
      top: 2px;
      left: 2px;
      transition: left var(--transition-fast);
      box-shadow: 0 1px 2px rgba(0, 0, 0, 0.15);
    }
    .switch.on .switch-knob {
      left: 20px;
    }

    /* ── Stats grid ── */
    .stats-grid {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 8px;
      margin-top: 12px;
    }

    .stat-box {
      background: var(--surface);
      border: 1px solid var(--border-subtle);
      border-radius: var(--radius-md);
      padding: 12px;
    }

    .stat-value {
      font-size: var(--font-lg);
      font-weight: 700;
      color: var(--text);
      font-family: 'SF Mono', 'Fira Code', 'Consolas', monospace;
    }

    .stat-rate {
      font-size: var(--font-sm);
      color: var(--green-text);
      margin-top: 2px;
    }

    .stat-label {
      display: flex;
      align-items: center;
      gap: 4px;
      font-size: var(--font-sm);
      color: var(--text-muted);
      margin-bottom: 4px;
    }

    .stat-reset-mini {
      display: inline-flex;
      align-items: center;
      margin-left: auto;
      opacity: 0;
      transition: opacity 0.15s;
      cursor: pointer;
      color: var(--text-muted);
    }
    .stat-box:hover .stat-reset-mini { opacity: 1; }
    .stat-reset-mini:hover { color: var(--accent); }

    .form-group { margin-bottom: 14px; }
    .form-label {
      display: block;
      font-size: var(--font-sm); font-weight: 500; color: var(--text-muted);
      margin-bottom: 4px;
      text-transform: uppercase; letter-spacing: 0.5px;
    }
    /* Marks a field the backend will refuse to start without, so the form
       says so before the save. The asterisk carries the explanation in its
       title for a pointer, and the snackbar repeats it on submit. */
    .required-mark {
      color: var(--red);
      margin-left: 3px;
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
    .form-input[readonly] {
      background: var(--border-subtle); color: var(--text-muted);
    }
    /* A list typed one entry per line (the split rules): monospace so the
       entries line up, and room for a pasted list rather than one line. */
    textarea.form-input {
      min-height: 96px;
      resize: vertical;
      font-family: 'SF Mono', 'Fira Code', 'Consolas', monospace;
      line-height: 1.5;
    }

    .rules-disclosure {
      margin: 0 14px 12px 110px;
      padding: 8px 10px;
      border: 1px solid var(--border-subtle);
      border-radius: var(--radius-md);
    }
    .rules-disclosure summary {
      cursor: pointer;
      color: var(--accent);
      font-size: var(--font-sm);
      font-weight: 500;
    }
    .rules-disclosure .rules-hide { display: none; }
    .rules-disclosure[open] .rules-show { display: none; }
    .rules-disclosure[open] .rules-hide { display: inline; }
    .rules-pre {
      margin: 8px 0 0;
      padding: 10px;
      max-height: 320px;
      overflow: auto;
      background: var(--border-subtle);
      border-radius: var(--radius-sm);
      color: var(--text);
      font-family: 'SF Mono', 'Fira Code', 'Consolas', monospace;
      font-size: var(--font-xs);
      line-height: 1.5;
      white-space: pre-wrap;
      overflow-wrap: anywhere;
    }

    .rules-editor-header {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 8px;
      margin-bottom: 8px;
    }
    .rules-count {
      color: var(--text-muted);
      font-size: var(--font-sm);
      font-variant-numeric: tabular-nums;
    }
    .rules-link-btn {
      min-height: 24px;
      padding: 2px 0;
      border: none;
      background: none;
      color: var(--accent);
      cursor: pointer;
      font: inherit;
      font-size: var(--font-sm);
      font-weight: 600;
    }
    .rules-link-btn:disabled { opacity: 0.45; cursor: default; }
    .rule-group-switch { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px; }
    .rule-group-chip, .rule-group-tab {
      display: inline-flex; align-items: center; gap: 5px;
      min-height: 26px; box-sizing: border-box; padding: 3px 10px;
      border: 1px solid var(--border-subtle); border-radius: 999px;
      background: var(--surface); color: var(--text-secondary);
      font: inherit; font-size: var(--font-xs); cursor: pointer;
    }
    .rule-group-chip.active, .rule-group-tab.selected {
      border-color: var(--accent); background: var(--accent); color: #fff; font-weight: 600;
    }
    .rule-group-chip:disabled { cursor: default; opacity: 0.6; }
    .rule-group-tabs { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
    .rule-group-active-tag {
      padding: 0 5px; border-radius: 999px; background: rgba(255, 255, 255, 0.25);
      font-size: var(--font-xs); font-weight: 500;
    }
    .rule-group-tab:not(.selected) .rule-group-active-tag {
      background: var(--border-subtle); color: var(--text-muted);
    }
    .rule-group-add { margin-left: 2px; }
    .rule-group-edit-row { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 8px; margin-top: 8px; }
    .rule-group-edit-row .rules-control-label { flex: 0 0 100%; margin: 0; }
    .rule-group-edit-row .form-input { flex: 1 1 160px; min-width: 0; }
    .rule-group-edit-row .rules-link-btn { min-height: 32px; padding: 2px 4px; }
    .rules-control-label {
      display: block;
      margin: 8px 0 4px;
      color: var(--text-muted);
      font-size: var(--font-xs);
    }
    .rules-match-list {
      max-height: 240px;
      overflow: auto;
      list-style: none;
      margin: 6px 0;
      padding: 0;
      border: 1px solid var(--border-subtle);
      border-radius: var(--radius-md);
    }
    .rules-match {
      display: flex;
      align-items: center;
      gap: 8px;
      padding: 6px 8px;
      border-bottom: 1px solid var(--border-subtle);
    }
    .rules-match:last-child { border-bottom: none; }
    .rules-match-text {
      flex: 1;
      min-width: 0;
      color: var(--text);
      font-family: 'SF Mono', 'Fira Code', 'Consolas', monospace;
      font-size: var(--font-xs);
      overflow-wrap: anywhere;
    }
    .rules-remove-btn {
      flex-shrink: 0;
      min-width: 24px;
      min-height: 24px;
      padding: 2px 6px;
      border: none;
      border-radius: var(--radius-sm);
      background: none;
      color: var(--text-muted);
      cursor: pointer;
    }
    .rules-remove-btn:hover { background: var(--red-bg); color: var(--red-text); }
    .rules-no-matches {
      margin: 6px 0;
      color: var(--text-muted);
      font-size: var(--font-xs);
    }
    .rules-add-row { display: flex; align-items: center; gap: 8px; }
    .rules-add-row .form-input { flex: 1; min-width: 0; }
    .rules-add-btn { flex-shrink: 0; }

    .rules-editor-overlay {
      position: fixed;
      inset: 0;
      z-index: 300;
      display: flex;
      align-items: center;
      justify-content: center;
      box-sizing: border-box;
      overflow: auto;
      padding: 16px;
      background: rgba(0,0,0,0.5);
      overscroll-behavior: contain;
      animation: fade-in 0.15s ease;
    }
    .rules-editor-panel {
      display: flex;
      flex-direction: column;
      gap: 12px;
      width: min(1100px, 100%);
      max-height: calc(100dvh - 32px);
      overflow: auto;
      box-sizing: border-box;
      padding: 16px;
      border-radius: var(--radius-lg);
      background: var(--surface);
      box-shadow: 0 8px 24px rgba(0,0,0,0.25);
    }
    .rules-editor-panel-head { display: flex; align-items: center; gap: 12px; }
    .rules-editor-title { flex: 1; margin: 0; font-size: var(--font-md); font-weight: 600; }
    .rules-bulk-textarea { min-height: 60vh; resize: vertical; flex: 1; }
    .rules-editor-actions { display: flex; justify-content: flex-end; gap: 10px; }

    .danger-zone {
      margin-top: 20px; padding: 14px;
      border: 1px solid var(--red-border);
      border-radius: var(--radius-md);
    }
    .danger-zone-label {
      font-size: var(--font-sm); font-weight: 600; color: var(--red-text);
      text-transform: uppercase; letter-spacing: 0.5px; margin-bottom: 8px;
    }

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

    .dialog-overlay {
      position: fixed; inset: 0;
      background: rgba(0,0,0,0.4);
      display: flex; align-items: center; justify-content: center;
      z-index: 200;
      animation: fade-in 0.15s ease;
    }
    @keyframes fade-in { from { opacity: 0; } }
    .dialog-box {
      background: var(--surface);
      border-radius: var(--radius-lg);
      padding: 24px; max-width: 320px; width: 90%;
      box-shadow: 0 8px 24px rgba(0,0,0,0.2);
    }
    .dialog-title { font-weight: 600; font-size: var(--font-md); margin-bottom: 8px; text-align: center; }
    .dialog-message { color: var(--text-secondary); font-size: var(--font-sm); margin-bottom: 20px; text-align: center; line-height: 1.5; }
    .dialog-actions { display: flex; gap: 10px; justify-content: center; }
    .dialog-btn {
      padding: 8px 20px; border-radius: var(--radius-pill);
      border: none; cursor: pointer;
      font-size: var(--font-sm); font-weight: 500; font-family: inherit;
      transition: opacity var(--transition-fast);
      display: inline-flex;
      align-items: center;
      gap: 4px;
    }
    .dialog-btn.cancel { background: var(--border-subtle); color: var(--text); }
    .dialog-btn.danger { background: var(--red); color: #fff; }
    .dialog-btn:hover { opacity: 0.85; }

    .btn-edit-bottom {
      width: 100%;
      padding: 8px;
      border-radius: var(--radius-md);
      border: 1px solid var(--border);
      background: var(--surface);
      color: var(--text);
      font-size: var(--font-sm);
      font-weight: 600;
      cursor: pointer;
      font-family: inherit;
      transition: opacity var(--transition-fast);
      display: inline-flex;
      align-items: center;
      justify-content: center;
      gap: 6px;
      line-height: 1;
    }
    .btn-edit-bottom svg {
      width: 14px;
      height: 14px;
    }
    .btn-edit-bottom:hover { opacity: 0.8; }
  `;

  // ── Render ───────────────────────────────────────────────────────────

  render() {
    const ep = this._entrypoint;
    const stats = ep ? ep.stats : null;
    const peer = ep?.options?.peer ?? '';
    const rules = ep?.options?.rules ?? [];
    const ruleGroups = ep?.options?.rule_groups ?? [];
    const activeRuleGroup = ep?.options?.active_rule_group ?? DEFAULT_RULE_GROUP;
    const ruleMatches = this._matchingRules();

    return html`
      <app-scaffold>
        <div slot="appBar" style="display:flex;align-items:center;gap:8px;">
          <button class="back-btn" @click=${() => this._handleBack()}>
            ${icon('chevron-left')}
          </button>
          <span class="page-title">${icon(typeIcon(this.entrypointType))}</span>

          ${this.mode === 'view' && ep
            ? html`
              ${ep.status === 'running'
                ? html`<button class="pill-btn danger appbar-action" @click=${() => this._handleStop()}>
                  ■ ${t('btnStop')}
                </button>`
                : html`<button class="pill-btn primary appbar-action" @click=${() => this._handleStart()}>
                  ▶ ${t('btnStart')}
                </button>`}
            `
            : html`
              <button class="pill-btn primary appbar-action" ?disabled=${this._saving} @click=${() => this._handleSave()}>
                ${icon('check')} ${t('btnSave')}
              </button>
            `}
        </div>

        <!-- ── VIEW MODE ───────────────────────────────────────────── -->
        ${this.mode === 'view' && ep
          ? html`
            <div class="status-banner ${ep.status}">
              <span class="status-dot-mini"></span>
              ${ep.status === 'running'
                ? t('statusRunning')
                : ep.status === 'error'
                  ? t('statusError')
                  : t('statusStopped')}
              ${ep.error ? html` — ${ep.error}` : ''}
              <span class="status-spacer"></span>
            </div>
            <!-- Running yet one-way: uplink without downlink, still on. The
                 events derive it (see _hubNoReflow), so the banner survives
                 the instantaneous rates flickering and clears on recovery. -->
            ${this.entrypointType === 'tun' && ep.status === 'running' && this._hubNoReflow(ep.events)
              ? html`
                <div class="status-banner degraded" @click=${() => this._navigate(`/entrypoint/${this.entrypointType}/${this.entrypointId}/events`)}>
                  <span class="status-dot-mini"></span>
                  <div style="flex:1;">
                    <div>${t('hubNoReflowTitle')}</div>
                    <div class="degraded-hint">${t('hubNoReflowHint')}</div>
                  </div>
                  <span style="color:var(--text-muted);">&rarr;</span>
                </div>
              `
              : nothing}
            ${this.entrypointType === 'tun' && ep.status === 'running' && ep.peer_transport === 'server-unreachable'
              ? html`
                <div class="status-banner degraded">
                  <span class="status-dot-mini"></span>
                  <div style="flex:1;">
                    <div>${t('serverUnreachableTitle')}</div>
                    <div class="degraded-hint">${t('serverUnreachableHint')}</div>
                  </div>
                </div>
              `
              : nothing}

            <div class="section">
              <div class="card">
                <div class="info-row">
                  <span class="info-label">${t('fieldName')}</span>
                  <span class="info-value text">${ep.name}</span>
                </div>
                <div class="info-row">
                  <span class="info-label">${t('fieldCreated')}</span>
                  <span class="info-value text">${formatTimestamp(ep.created_at)}</span>
                </div>
                ${this.entrypointType === 'p2p' || this._usesDevice
                  ? ''
                  : html`
                <div class="info-row">
                  <span class="info-label">${t('fieldTunnelId')}</span>
                  <span class="info-value uuid">${ep.id ?? '—'}</span>
                  ${ep.id
                    ? html`<button class="copy-btn-mini" @click=${() => this._handleCopy(ep.id)}>
                      ${icon('copy')}
                    </button>`
                    : ''}
                </div>`}
                <div class="info-row">
                  <span class="info-label">${this._usesDevice ? t('fieldNet') : t('fieldBindAddress')}</span>
                  <span class="info-value">${ep.entrypoint}</span>
                </div>
                ${this._usesDevice
                  ? html`
                    ${ep.options?.mtu
                      ? html`<div class="info-row"><span class="info-label">${t('fieldMTU')}</span><span class="info-value text">${ep.options.mtu}</span></div>`
                      : ''}
                    ${ep.options?.device_name
                      ? html`<div class="info-row"><span class="info-label">${t('fieldDeviceName')}</span><span class="info-value text">${ep.options.device_name}</span></div>`
                      : ''}
                    <!-- What this spoke asked to share, and what its hub
                         actually approved: the two are not the same value, and
                         only the second reaches the hub's peers. A hub that
                         approved nothing has no routes row at all. A tungo split
                         shares nothing at all, so neither row is its business. -->
                    ${this.entrypointType === 'tun' && ep.options?.share_lan
                      ? html`<div class="info-row"><span class="info-label">${t('fieldShareLAN')}</span><span class="info-value text">${ep.options.share_lan}</span></div>`
                      : ''}
                    ${this.entrypointType === 'tun'
                      ? html`
                    <div class="info-row">
                      <span class="info-label">${t('fieldDirect')}</span>
                      <span class="info-value text">${ep.options?.direct ? t('directOn') : t('directOff')}</span>
                    </div>
                    ${ep.lan_routes?.length
                      ? html`<div class="info-row"><span class="info-label">${t('fieldLANRoutes')}</span><span class="info-value text">${ep.lan_routes.join(', ')}</span></div>`
                      : ''}`
                      : ''}
                    ${ep.options?.routes
                      ? html`<div class="info-row"><span class="info-label">${t('fieldRoutes')}</span><span class="info-value text">${ep.options.routes}</span></div>`
                      : ''}
                    ${ep.options?.dns
                      ? html`<div class="info-row"><span class="info-label">${t('fieldDNS')}</span><span class="info-value text">${ep.options.dns}</span></div>`
                      : ''}
                    <!-- A split without a peer exits through this relay server.
                         The password is never shown; nothing to show for it. -->
                    ${this.entrypointType === 'tungo' && !peer && ep.options?.upstream?.addr
                      ? html`<div class="info-row">
                          <span class="info-label">${t('fieldUpstreamAddr')}</span>
                          <span class="info-value text">${ep.options.upstream.addr} · ${(ep.options.upstream.transport || 'tcp').toUpperCase()}</span>
                        </div>`
                      : ''}
                    <!-- The split itself. An empty list is a working split
                         (everything direct), so it is shown rather than
                         hidden as "not configured". -->
                    ${this.entrypointType === 'tungo'
                      ? html`
                        <div class="info-row">
                          <span class="info-label">${t('fieldUDP')}</span>
                          <span class="info-value text">${ep.options?.udp === false ? t('directOff') : t('directOn')}</span>
                        </div>
                        ${ruleGroups.length > 1
                          ? html`
                        <div class="info-row">
                          <span class="info-label">${t('fieldRuleGroups')}</span>
                          <span class="info-value text rule-group-switch">
                            ${ruleGroups.map(group => html`
                              <button type="button"
                                class="rule-group-chip ${group.name === activeRuleGroup ? 'active' : ''}"
                                aria-pressed=${group.name === activeRuleGroup ? 'true' : 'false'}
                                ?disabled=${this._switchingRuleGroup !== ''}
                                @click=${() => this._switchRuleGroup(group.name)}>
                                ${group.name}
                              </button>
                            `)}
                          </span>
                        </div>`
                          : nothing}
                        <div class="info-row">
                          <span class="info-label">${t('fieldRules')}</span>
                          <span class="info-value text">
                            ${rules.length === 0
                              ? t('rulesEmptyDirect')
                              : rules.length <= 8
                                ? rules.join(', ')
                                : t('rulesCount', { n: rules.length })}
                          </span>
                        </div>
                        ${rules.length > 8
                          ? html`
                            <details class="rules-disclosure">
                              <summary>
                                <span class="rules-show">${t('rulesShowAll', { n: rules.length })}</span>
                                <span class="rules-hide">${t('rulesHideAll', { n: rules.length })}</span>
                              </summary>
                              <pre class="rules-pre" role="region" tabindex="0" aria-label=${t('fieldRules')}>${rules.join('\n')}</pre>
                            </details>
                          `
                          : nothing}
                      `
                      : ''}
                    ${peer
                      ? html`<div class="info-row">
                          <span class="info-label">${t('entrypointPeerKey')}</span>
                          <span class="info-value ${this._showPeer ? '' : 'masked'}">${this._showPeer ? peer : maskKey(peer)}</span>
                          <button class="copy-btn-mini" @click=${() => this._handleCopy(peer)}>
                            ${icon('copy')}
                          </button>
                          <button class="copy-btn-mini" title="${this._showPeer ? t('hideKey') : t('revealKey')}"
                            @click=${() => { this._showPeer = !this._showPeer; }}>
                            ${icon(this._showPeer ? 'eye-off' : 'eye')}
                          </button>
                        </div>
                        ${this._renderTransport(ep)}
                        <div class="p2p-hint">${this.entrypointType === 'tun' ? t('tunPeerHint') : t('tungoPeerHint')}</div>`
                      : ''}
                  `
                  : this.entrypointType === 'p2p'
                  ? html`
                    <div class="info-row">
                      <span class="info-label">${t('entrypointPeerKey')}</span>
                      <span class="info-value ${this._showPeer ? '' : 'masked'}">${this._showPeer ? peer : maskKey(peer)}</span>
                      ${peer
                        ? html`<button class="copy-btn-mini" @click=${() => this._handleCopy(peer)}>
                          ${icon('copy')}
                        </button>
                        <button class="copy-btn-mini" title="${this._showPeer ? t('hideKey') : t('revealKey')}"
                          @click=${() => { this._showPeer = !this._showPeer; }}>
                          ${icon(this._showPeer ? 'eye-off' : 'eye')}
                        </button>`
                        : ''}
                    </div>
                    ${this._renderTransport(ep)}
                    <div class="info-row">
                      <span class="info-label">${t('fieldProtocol')}</span>
                      <span class="info-value text">
                        ${(ep.options?.protocol === 'udp' ? 'udp' : 'tcp').toUpperCase()}
                      </span>
                    </div>
                    <div class="p2p-hint">${t('p2pEntryHint')}</div>
                  `
                  : ''}
              </div>

              <!-- Stats grid -->
              ${stats
                ? html`
                  <div class="stats-grid">
                    <div class="stat-box">
                      <div class="stat-label">${t('statTotalConns')} <span class="stat-reset-mini" @click=${() => this._handleResetStats('conns')} title="${t('btnResetStats')}">${icon('rotate-cw')}</span></div>
                      <div class="stat-value">${formatNumber(stats.total_conns)}</div>
                      <div class="stat-rate">${formatNumber(stats.current_conns)} active · ${stats.request_rate.toFixed(2)} conns/s</div>
                    </div>
                    <div class="stat-box">
                      <div class="stat-label">${t('statTotalErrors')} <span class="stat-reset-mini" @click=${() => this._handleResetStats('errors')} title="${t('btnResetStats')}">${icon('rotate-cw')}</span></div>
                      <div class="stat-value">${formatNumber(stats.total_errs)}</div>
                    </div>
                    <div class="stat-box">
                      <div class="stat-label">${t('p2pColDown')} <span class="stat-reset-mini" @click=${() => this._handleResetStats('output')} title="${t('btnResetOutput')}">${icon('rotate-cw')}</span></div>
                      <div class="stat-value">${formatBytes(stats.output_bytes)}</div>
                      <div class="stat-rate">${formatRate(stats.output_rate_bytes)}</div>
                    </div>
                    <div class="stat-box">
                      <div class="stat-label">${t('p2pColUp')} <span class="stat-reset-mini" @click=${() => this._handleResetStats('input')} title="${t('btnResetInput')}">${icon('rotate-cw')}</span></div>
                      <div class="stat-value">${formatBytes(stats.input_bytes)}</div>
                      <div class="stat-rate">${formatRate(stats.input_rate_bytes)}</div>
                    </div>
                  </div>
                `
                : ''}
            </div>

            ${this.mode === 'view' && ep && this.entrypointType === 'tungo'
              ? html`
                <div class="section">
                  <a class="entry-card requests-entry"
                    href=${`/entrypoint/${this.entrypointType}/${this.entrypointId}/requests`}
                    @click=${(event: Event) => {
                      event.preventDefault();
                      this._navigate(`/entrypoint/${this.entrypointType}/${this.entrypointId}/requests`);
                    }}>
                    <span class="entry-icon" aria-hidden="true">${icon('branch')}</span>
                    <span class="entry-copy">
                      <span class="entry-title">${t('requestsEntryTitle')}</span>
                      <span class="entry-desc">${this._latestRequestLine()}</span>
                    </span>
                    <span class="entry-chevron" aria-hidden="true">${icon('chevron-right')}</span>
                  </a>
                </div>
              `
              : nothing}

            ${this.mode === 'view' && this._entrypoint && this.entrypointType === 'tun'
              ? html`
                <div class="section">
                  <div class="card" style="padding:0;">
                    <div style="display:flex;align-items:center;gap:12px;padding:14px 16px;cursor:pointer;"
                      @click=${() => this._navigate(`/entrypoint/${this.entrypointType}/${this.entrypointId}/peers`)}>
                      <span style="color:var(--accent);">${icon('users')}</span>
                      <div style="flex:1;">
                        <div style="font-size:var(--font-sm);font-weight:600;">${t('entrypointPeersTitle')}</div>
                        <div style="font-size:var(--font-sm);color:var(--text-muted);">
                          ${this._entrypoint.options?.blocked_peers?.length
                            ? t('entrypointPeersBlockedCount', { n: this._entrypoint.options.blocked_peers.length })
                            : t('entrypointPeersDesc')}
                        </div>
                      </div>
                      <span style="color:var(--text-muted);">&rarr;</span>
                    </div>
                  </div>
                </div>
              `
              : nothing}

            ${this.mode === 'view' && this._entrypoint
              ? html`
                <div class="section">
                  <a class="entry-card"
                    href=${`/entrypoint/${this.entrypointType}/${this.entrypointId}/events`}
                    @click=${(event: Event) => {
                      event.preventDefault();
                      this._navigate(`/entrypoint/${this.entrypointType}/${this.entrypointId}/events`);
                    }}>
                    <span class="entry-icon" aria-hidden="true">${icon('activity')}</span>
                    <span class="entry-copy">
                      <span class="entry-title">${t('eventsEntryTitle')}</span>
                      <span class="entry-desc">${this._latestEventLine(this._entrypoint.events)}</span>
                    </span>
                    <span class="entry-chevron" aria-hidden="true">${icon('chevron-right')}</span>
                  </a>
                </div>
              `
              : nothing}

            <div class="section">
              <button class="btn-edit-bottom" @click=${() => this._enterEdit()}>
                ${icon('edit')} ${t('btnEdit')}
              </button>
            </div>
          `
          : ''}

        <!-- ── EDIT / CREATE MODE ──────────────────────────────────── -->
        ${this.mode !== 'view'
          ? html`
            <div class="section">
              <div class="card" style="padding:16px;">
                <!-- What a device entrypoint is and what it needs, before the
                     fields it implies: the device is the one thing here that can
                     make the save fail. -->
                ${this._usesDevice
                  ? html`
                    <div class="p2p-hint warn">${t('tunPrivilegeHint')}</div>
                    <div class="p2p-hint">${this.entrypointType === 'tun' ? t('tunPeerHint') : t('tungoPeerHint')}</div>
                  `
                  : ''}

                <!-- A p2p or device entrypoint has no tunnel id to route by. -->
                ${this.entrypointType === 'p2p' || this._usesDevice
                  ? ''
                  : html`
                <div class="form-group">
                  <label class="form-label">${t('fieldTunnelId')}</label>
                  <input class="form-input"
                    ?readonly=${this.mode === 'edit'}
                    .value=${this._tunnelId}
                    placeholder="${t('tunnelIdPlaceholder')}"
                    @input=${(e: Event) => { this._tunnelId = (e.target as HTMLInputElement).value; }}>
                </div>`}

                <div class="form-group">
                  <label class="form-label">${t('fieldName')}</label>
                  <input class="form-input" .value=${this._name} placeholder="${t('entrypointNamePlaceholder')}"
                    @input=${(e: Event) => { this._name = (e.target as HTMLInputElement).value; }}>
                </div>

                ${this._usesDevice
                  ? html`
                    <div class="form-group">
                      <label class="form-label">${t('fieldNet')}</label>
                      <input class="form-input" .value=${this._net} placeholder="10.10.0.2/24"
                        @input=${(e: Event) => { this._net = (e.target as HTMLInputElement).value; }}>
                      <!-- What makes the two ends agree. The hub's assignment
                           lives on the hub's own peers page, which this page has
                           no view of — it knows only the net being typed here and
                           the hub's key — so the hint points there rather than
                           restating a subnet it cannot know. A tungo split's
                           address is not assigned by anyone: its peer is a p2p
                           tunnel, not a tun hub. -->
                      ${this.entrypointType === 'tun'
                        ? html`<div class="p2p-hint">${t('tunNetMatchesHub')}</div>`
                        : ''}
                    </div>
                    <!-- A split has two mutually exclusive exits, so it picks
                         one first: a p2p peer's tunnel, or a relay server dialled
                         directly. The switch is off by default (a new split dials
                         what the operator configures) and follows the saved
                         object when one is loaded. A tun hub and a p2p entrypoint
                         always dial a peer key and show no switch. -->
                    ${this.entrypointType === 'tungo'
                      ? html`
                    <div class="switch-row">
                      <span class="switch-label">${t('fieldUseP2P')}</span>
                      <div class="switch ${this._p2p ? 'on' : ''}" @click=${this._toggleP2P}>
                        <div class="switch-knob"></div>
                      </div>
                    </div>
                    <div class="p2p-hint">${this._p2p ? t('p2pModeHint') : t('directModeHint')}</div>
                    <div class="switch-row">
                      <span class="switch-label">${t('fieldUDP')}</span>
                      <div class="switch ${this._udp ? 'on' : ''}" @click=${() => { this._udp = !this._udp; }}>
                        <div class="switch-knob"></div>
                      </div>
                    </div>
                    <div class="p2p-hint">${t('fieldUDPHint')}</div>`
                      : ''}
                    ${this._wantP2P
                      ? html`
                    <!-- The peer this device dials: the hub's key for a tun
                         spoke, the other end's key for a split riding p2p. -->
                    <div class="form-group">
                      <label class="form-label">
                        ${t('entrypointPeerKey')}<span class="required-mark" title="${t('requiredField')}">*</span>
                      </label>
                      <input class="form-input" .value=${this._peer} placeholder="${t('peersKeyPlaceholder')}"
                        @input=${(e: Event) => { this._peer = (e.target as HTMLInputElement).value; }}>
                      ${this.entrypointType === 'tungo'
                        ? html`<div class="p2p-hint">${t('upstreamP2PNote')}</div>`
                        : ''}
                    </div>`
                      : html`
                    <!-- The split's direct exit: a relay server. -->
                    <div class="form-group">
                      <label class="form-label">${t('fieldUpstreamAddr')}</label>
                      <input class="form-input" .value=${this._upstreamAddr} placeholder="${t('upstreamAddrPlaceholder')}"
                        @input=${(e: Event) => { this._upstreamAddr = (e.target as HTMLInputElement).value; }}>
                      <div class="p2p-hint">${t('upstreamHint')}</div>
                    </div>
                    <div class="form-group">
                      <label class="form-label">${t('fieldUpstreamTransport')}</label>
                      <select class="form-input" .value=${this._upstreamTransport}
                        @change=${(e: Event) => { this._upstreamTransport = (e.target as HTMLSelectElement).value; }}>
                        ${['tcp', 'tls', 'ws', 'wss'].map((tr) => html`
                          <option value=${tr} ?selected=${this._upstreamTransport === tr}>${tr}</option>
                        `)}
                      </select>
                    </div>
                    <details class="rules-disclosure" ?open=${this._upstreamAdvancedOpen}
                      @toggle=${(e: Event) => { this._upstreamAdvancedOpen = (e.target as HTMLDetailsElement).open; }}>
                      <summary>
                        <span class="rules-show">${t('upstreamAdvanced')}</span>
                        <span class="rules-hide">${t('upstreamAdvanced')}</span>
                      </summary>
                      <div class="form-group">
                        <label class="form-label">${t('fieldUpstreamServerName')}</label>
                        <input class="form-input" .value=${this._upstreamServerName} placeholder="${t('upstreamServerNamePlaceholder')}"
                          @input=${(e: Event) => { this._upstreamServerName = (e.target as HTMLInputElement).value; }}>
                      </div>
                      ${this._upstreamTransport === 'ws' || this._upstreamTransport === 'wss'
                        ? html`
                      <div class="form-group">
                        <label class="form-label">${t('fieldUpstreamPath')}</label>
                        <input class="form-input" .value=${this._upstreamPath} placeholder="/ws"
                          @input=${(e: Event) => { this._upstreamPath = (e.target as HTMLInputElement).value; }}>
                      </div>`
                        : ''}
                      ${this._upstreamTransport === 'tls' || this._upstreamTransport === 'wss'
                        ? html`
                      <div class="switch-row">
                        <span class="switch-label">${t('fieldUpstreamInsecure')}</span>
                        <div class="switch ${this._upstreamInsecure ? 'on' : ''}"
                          @click=${() => { this._upstreamInsecure = !this._upstreamInsecure; }}>
                          <div class="switch-knob"></div>
                        </div>
                      </div>`
                        : ''}
                      <div class="form-group">
                        <label class="form-label">${t('fieldUpstreamUsername')}</label>
                        <input class="form-input" .value=${this._upstreamUsername} autocomplete="off"
                          @input=${(e: Event) => { this._upstreamUsername = (e.target as HTMLInputElement).value; }}>
                      </div>
                      <div class="form-group">
                        <label class="form-label">${t('fieldUpstreamPassword')}</label>
                        <input class="form-input" type="password" .value=${this._upstreamPassword}
                          autocomplete="new-password"
                          placeholder="${this._upstreamHasPassword ? t('upstreamPasswordKeep') : ''}"
                          @input=${(e: Event) => { this._upstreamPassword = (e.target as HTMLInputElement).value; }}>
                      </div>
                    </details>`
                      }
                    <div class="form-group">
                      <label class="form-label">${t('fieldMTU')}</label>
                      <input class="form-input" type="number" .value=${this._mtu ? String(this._mtu) : ''} placeholder="1300"
                        @input=${(e: Event) => { this._mtu = parseInt((e.target as HTMLInputElement).value, 10) || 0; }}>
                    </div>
                    <div class="form-group">
                      <label class="form-label">${t('fieldDeviceName')}</label>
                      <input class="form-input" .value=${this._deviceName} placeholder="wisper0"
                        @input=${(e: Event) => { this._deviceName = (e.target as HTMLInputElement).value; }}>
                      <div class="p2p-hint">${t('fieldDeviceNameHint')}</div>
                    </div>
                    <div class="form-group">
                      <label class="form-label">${t('fieldRoutes')}</label>
                      <!-- The split's safe default is both catch-alls: a
                           v4-only list leaves every IPv6 flow on the phone's
                           own network, around the split. An empty field gets
                           that default; an explicit list, even one catch-all
                           alone, is stored exactly as written. -->
                      <input class="form-input" .value=${this._routes}
                        placeholder="${this.entrypointType === 'tungo' ? '0.0.0.0/0, ::/0' : '0.0.0.0/0'}"
                        @input=${(e: Event) => { this._routes = (e.target as HTMLInputElement).value; }}>
                      <!-- A split has no hub subnet to fall back to: what it
                           carries is decided by the rules below, not by the
                           net it was assigned. -->
                      <div class="p2p-hint">${t(this.entrypointType === 'tungo' ? 'fieldTungoRoutesHint' : 'fieldRoutesHint')}</div>
                    </div>
                    <div class="form-group">
                      <label class="form-label">${t('fieldDNS')}</label>
                      <!-- A tun spoke asks its hub (10.10.0.1); a split has no
                           hub DNS, so its example is the home gateway whose
                           split DNS answers the listed names. -->
                      <input class="form-input" .value=${this._dns}
                        placeholder="${this.entrypointType === 'tungo' ? '192.168.100.100' : '10.10.0.1'}"
                        @input=${(e: Event) => { this._dns = (e.target as HTMLInputElement).value; }}>
                    </div>
                    ${this.entrypointType === 'tungo'
                      ? html`
                    <!-- The split: one destination per line, because the list is
                         read and edited as a list of hosts, not as a sentence.
                         Listed traffic rides the tunnel to the peer above; the
                         rest leaves through this device's own network. -->
                    <div class="form-group">
                      <label class="form-label">${t('fieldRuleGroups')}</label>
                      <div class="rule-group-tabs">
                        ${this._ruleGroups.map((group, index) => html`
                          <button type="button"
                            class="rule-group-tab ${index === this._ruleGroupIndex ? 'selected' : ''}"
                            aria-pressed=${index === this._ruleGroupIndex ? 'true' : 'false'}
                            @click=${() => this._selectRuleGroup(index)}>
                            ${group.name.trim() || t('ruleGroupUnnamed')}
                            ${this._ruleGroupIsActive(index)
                              ? html`<span class="rule-group-active-tag">${t('ruleGroupActive')}</span>`
                              : nothing}
                          </button>
                        `)}
                        <button type="button" class="rules-link-btn rule-group-add"
                          @click=${() => this._addRuleGroup()}>
                          + ${t('ruleGroupAdd')}
                        </button>
                      </div>
                      <div class="rule-group-edit-row">
                        <label class="rules-control-label" for="rule-group-name">${t('ruleGroupName')}</label>
                        <input id="rule-group-name" name="rule-group-name" class="form-input"
                          .value=${this._ruleGroups[this._ruleGroupIndex]?.name ?? ''}
                          placeholder=${t('ruleGroupNamePlaceholder')}
                          @input=${(e: Event) => { this._renameRuleGroup(this._ruleGroupIndex, (e.target as HTMLInputElement).value); }}>
                        <button type="button" class="rules-link-btn rule-group-active-btn"
                          ?disabled=${this._ruleGroupIsActive(this._ruleGroupIndex) || !(this._ruleGroups[this._ruleGroupIndex]?.name.trim())}
                          @click=${() => { this._setActiveRuleGroup(this._ruleGroupIndex); }}>
                          ${this._ruleGroupIsActive(this._ruleGroupIndex) ? t('ruleGroupActive') : t('ruleGroupSetActive')}
                        </button>
                        <button type="button" class="rules-link-btn rule-group-delete"
                          ?disabled=${this._ruleGroups.length <= 1}
                          @click=${() => { this._deleteRuleGroup(this._ruleGroupIndex); }}>
                          ${t('ruleGroupDelete')}
                        </button>
                      </div>
                      <div class="p2p-hint">${t('fieldRuleGroupsHint')}</div>
                    </div>
                    <div class="form-group">
                      <label class="form-label">${t('fieldRules')}</label>
                      <div class="rules-editor-header">
                        <span class="rules-count">${this._ruleCountLabel()}</span>
                        <button type="button" class="rules-link-btn" @click=${() => { this._rules = '0.0.0.0/0\n::/0'; }}>
                          ${t('rulesAllTraffic')}
                        </button>
                        <button type="button" class="rules-link-btn" @click=${this._openRulesEditor}>
                          ${t('rulesEditAll')}
                        </button>
                      </div>
                      <label class="rules-control-label" for="rules-search">${t('rulesSearchLabel')}</label>
                      <search>
                        <input id="rules-search" name="q" type="search" class="form-input"
                          .value=${this._rulesSearch} placeholder=${t('rulesSearchPlaceholder')}
                          @input=${(e: Event) => { this._rulesSearch = (e.target as HTMLInputElement).value; }}>
                      </search>
                      ${this._rulesSearch.trim()
                        ? html`
                          <ul class="rules-match-list" aria-label=${t('rulesSearchLabel')}>
                            ${ruleMatches.map((rule) => html`
                              <li class="rules-match">
                                <span class="rules-match-text">${rule.value}</span>
                                <button type="button" class="rules-remove-btn"
                                  aria-label=${t('rulesRemove', { rule: rule.value })}
                                  title=${t('rulesRemove', { rule: rule.value })}
                                  @click=${() => this._removeRule(rule.line)}>✕</button>
                              </li>
                            `)}
                          </ul>
                          ${ruleMatches.length === 0
                            ? html`<div class="rules-no-matches">${t('rulesNoMatches')}</div>`
                            : nothing}
                        `
                        : nothing}
                      <form @submit=${(e: SubmitEvent) => { e.preventDefault(); this._addRule(); }}>
                        <label class="rules-control-label" for="rules-add">${t('rulesAddLabel')}</label>
                        <div class="rules-add-row">
                          <input id="rules-add" name="rule" class="form-input"
                            .value=${this._newRule} placeholder=${t('rulesAddPlaceholder')}
                            @input=${(e: Event) => { this._newRule = (e.target as HTMLInputElement).value; }}>
                          <button type="submit" class="pill-btn primary rules-add-btn">${t('rulesAdd')}</button>
                        </div>
                      </form>
                      <div class="p2p-hint">${t('fieldRulesHint')}</div>
                    </div>`
                      : ''}
                    ${this.entrypointType === 'tun'
                      ? html`
                    <!-- LAN sharing, last: the subnets of this node's own LAN the
                         hub may let its peers reach, and the backend that runs
                         them. Opt-in and decided by the hub (its peers page shows
                         what was approved), so a spoke that shares nothing never
                         has to read it. -->
                    <div class="form-group">
                      <label class="form-label">${t('fieldShareLAN')}</label>
                      <input class="form-input" .value=${this._shareLAN} placeholder="192.168.1.0/24"
                        @input=${(e: Event) => { this._shareLAN = (e.target as HTMLInputElement).value; }}>
                      <div class="p2p-hint">${t('fieldShareLANHint')}</div>
                    </div>
                    <div class="switch-row" @click=${() => {
                      this._shareMode = this._cycleOption(this._shareMode, [...EntrypointDetailPage.SHARE_MODES]);
                      this.requestUpdate();
                    }}>
                      <span class="switch-label">${t('fieldShareMode')}</span>
                      <span class="protocol-value">
                        ${this._shareModeLabel(this._shareMode)}
                        ${icon('chevron-right')}
                      </span>
                    </div>
                    <div class="p2p-hint">${t('fieldShareModeHint')}</div>
                    <div class="switch-row">
                      <span class="switch-label">${t('fieldDirect')}</span>
                      <div class="switch ${this._direct ? 'on' : ''}"
                        @click=${() => { this._direct = !this._direct; }}>
                        <div class="switch-knob"></div>
                      </div>
                    </div>
                    <div class="p2p-hint">${t('fieldDirectHint')}</div>`
                      : ''}
                  `
                  : html`
                <div class="form-group">
                  <label class="form-label">${t('fieldBindAddress')}</label>
                  <input class="form-input" .value=${this._endpoint} placeholder="0.0.0.0:9090"
                    @input=${(e: Event) => { this._endpoint = (e.target as HTMLInputElement).value; }}>
                </div>`}

                <!-- The peer key and the controls only a p2p entrypoint has. A
                     device entrypoint's key sits above, with the device it
                     dials from. -->
                ${this.entrypointType === 'p2p'
                  ? html`
                    <div class="form-group">
                      <label class="form-label">
                        ${t('entrypointPeerKey')}<span class="required-mark" title="${t('requiredField')}">*</span>
                      </label>
                      <input class="form-input" .value=${this._peer} placeholder="${t('peersKeyPlaceholder')}"
                        @input=${(e: Event) => { this._peer = (e.target as HTMLInputElement).value; }}>
                    </div>
                    <!-- No keepalive, no ttl: this entrypoint reaches its hub
                         over p2p and nothing else, the handshake that registers
                         its address is sent either way, and a hub's route table
                         has no TTL to refresh. Both controls would set values
                         nothing reads. See tunnel/entrypoint/tun.go. -->
                    <div class="switch-row" @click=${() => {
                      this._protocol = this._protocol === 'tcp' ? 'udp' : 'tcp';
                    }}>
                      <span class="switch-label">${t('fieldProtocol')}</span>
                      <span class="protocol-value">
                        ${this._protocol === 'udp' ? t('protocolUdp') : t('protocolTcp')}
                        ${icon('chevron-right')}
                      </span>
                    </div>
                    ${this._protocol === 'udp'
                      ? html`
                    <div class="switch-row">
                      <span class="switch-label">${t('switchKeepalive')}</span>
                      <div class="switch ${this._keepalive ? 'on' : ''}"
                        @click=${() => { this._keepalive = !this._keepalive; }}>
                        <div class="switch-knob"></div>
                      </div>
                    </div>
                    <div class="p2p-hint">${t('keepaliveHint')}</div>`
                      : ''}
                  `
                  : ''}

                ${this.mode === 'edit'
                  ? html`
                    <div class="danger-zone">
                      <div class="danger-zone-label">${t('dangerZone')}</div>
                      <button class="pill-btn danger" @click=${() => { this._showDeleteDialog = true; }}>
                        ${icon('trash')} ${t('btnDelete')}
                      </button>
                    </div>
                  `
                  : ''}
              </div>
            </div>
          `
          : ''}

        ${this._snackbar ? html`<div class="toast">${this._snackbar}</div>` : ''}

        ${this._showResetDialog
          ? html`
            <div class="dialog-overlay" @click=${() => { this._showResetDialog = false; }}>
              <div class="dialog-box" @click=${(e: Event) => e.stopPropagation()}>
                <div class="dialog-title">${t('resetStatsConfirmTitle')}</div>
                <div class="dialog-message">${t('resetStatsConfirm')}</div>
                <div class="dialog-actions">
                  <button class="dialog-btn cancel" @click=${() => { this._showResetDialog = false; }}>
                    ${t('btnCancel')}
                  </button>
                  <button class="dialog-btn danger" @click=${() => this._doResetStats()}>
                    ${t('btnResetStats')}
                  </button>
                </div>
              </div>
            </div>
          `
          : ''}

        ${this._showDeleteDialog
          ? html`
            <div class="dialog-overlay" @click=${() => { this._showDeleteDialog = false; }}>
              <div class="dialog-box" @click=${(e: Event) => e.stopPropagation()}>
                <div class="dialog-title">${t('deleteConfirmTitle')}</div>
                <div class="dialog-message">${t('deleteConfirmMessage')}</div>
                <div class="dialog-actions">
                  <button class="dialog-btn cancel" @click=${() => { this._showDeleteDialog = false; }}>
                    ${t('btnCancel')}
                  </button>
                  <button class="dialog-btn danger" @click=${() => this._handleDelete()}>
                    ${t('btnDelete')}
                  </button>
                </div>
              </div>
            </div>
          `
          : ''}
      </app-scaffold>

      ${this._rulesEditorOpen
        ? html`
          <div class="rules-editor-overlay" @keydown=${this._handleRulesEditorKeydown}>
            <div class="rules-editor-panel" role="dialog" aria-modal="true" aria-labelledby="rules-editor-title">
              <div class="rules-editor-panel-head">
                <h2 id="rules-editor-title" class="rules-editor-title">${t('fieldRules')}</h2>
                <span class="rules-count">${this._ruleCountLabel(this._rulesDraft)}</span>
              </div>
              <textarea id="rules-bulk-editor" class="form-input rules-bulk-textarea"
                aria-label=${t('fieldRules')} spellcheck="false"
                .value=${this._rulesDraft}
                @input=${(e: Event) => { this._rulesDraft = (e.target as HTMLTextAreaElement).value; }}></textarea>
              <div class="rules-editor-actions">
                <button type="button" class="dialog-btn cancel" @click=${() => this._closeRulesEditor(false)}>
                  ${t('rulesCancel')}
                </button>
                <button type="button" class="pill-btn primary" @click=${() => this._closeRulesEditor(true)}>
                  ${t('rulesDone')}
                </button>
              </div>
            </div>
          </div>
        `
        : nothing}
    `;
  }

}
