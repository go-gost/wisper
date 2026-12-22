const __vite__mapDeps=(i,m=__vite__mapDeps,d=(m.f||(m.f=["assets/index-CpDA0BgI.js","assets/index-BPj8V9nW.css"])))=>i.map(i=>d[i]);
import{a as x,G as k,v as f,h as T,d as D,c as e,A as h,b as a,_ as m,w as R,l as P,n as S,x as A,u as E,i as I,t as N}from"./index-CpDA0BgI.js";import{e as z,d as q,m as b,c as v,a as _,b as g,n as w,r as o}from"./format-C-hL5I1e.js";import{i as p}from"./app-scaffold-DcMJVMn3.js";import{t as C}from"./type-icons-DvFgXXJ2.js";import{a as L}from"./transport-DsjtwqCs.js";import{t as y,a as $}from"./vpn-CjzHqHfU.js";import{c as O}from"./clipboard-C3x8_sid.js";import{r as U}from"./entrypoint-request-BJdL8PIp.js";var M=Object.defineProperty,F=Object.getOwnPropertyDescriptor,n=(t,s,l,d)=>{for(var u=d>1?void 0:d?F(s,l):s,i=t.length-1,c;i>=0;i--)(c=t[i])&&(u=(d?c(s,l,u):c(u))||u);return d&&u&&M(s,l,u),u};let r=class extends x{constructor(){super(...arguments),this.entrypointType="tcp",this.entrypointId="",this._poll=0,this._requestBackend=new k,this._latestRequestFor="",this.mode="view",this._entrypoint=null,this._latestRequest=null,this._saving=!1,this._snackbar="",this._showDeleteDialog=!1,this._showResetDialog=!1,this._resetKind="",this._name="",this._endpoint="",this._tunnelId="",this._peer="",this._showPeer=!1,this._p2p=!1,this._showTransportDetail=!1,this._formId="",this._protocol="tcp",this._keepalive=!0,this._net="",this._mtu=0,this._deviceName="",this._routes="",this._dns="",this._rules="",this._udp=!0,this._rulesSearch="",this._newRule="",this._rulesEditorOpen=!1,this._rulesDraft="",this._rulesEditorTrigger=null,this._shareLAN="",this._shareMode="auto",this._direct=!1,this._upstreamAddr="",this._upstreamTransport="tcp",this._upstreamServerName="",this._upstreamInsecure=!1,this._upstreamPath="",this._upstreamUsername="",this._upstreamPassword="",this._upstreamHasPassword=!1,this._upstreamAdvancedOpen=!1,this._unsubs=[]}connectedCallback(){super.connectedCallback(),this._load(),this._poll=window.setInterval(()=>{f()},5e3),this._unsubs.push(T(()=>{this._load(),this.requestUpdate()}))}disconnectedCallback(){window.clearInterval(this._poll),this._poll=0,this._setRulesBackgroundInert(!1),super.disconnectedCallback();for(const t of this._unsubs)t();this._unsubs=[]}updated(t){t.has("_rulesEditorOpen")&&(this._setRulesBackgroundInert(this._rulesEditorOpen),this._rulesEditorOpen?this.renderRoot.querySelector(".rules-bulk-textarea")?.focus():(this._rulesEditorTrigger?.focus(),this._rulesEditorTrigger=null))}_load(){const t=this.entrypointId,s=window.location.search.includes("edit");if(t==="new"||!t){if(this.mode==="create")return;this.mode="create",this._entrypoint=null,this._latestRequest=null,this._latestRequestFor="",this._resetForm();return}if(this.mode==="edit"&&this._entrypoint?.id===t)return;const l=D().find(d=>d.id===t);l&&(this._entrypoint=l,this._loadLatestRequest(l),s?(this.mode="edit",this._populateForm(l)):(this.mode!=="edit"||this._entrypoint?.id!==t)&&(this.mode="view",this._populateForm(l)))}_loadLatestRequest(t){this.entrypointType!=="tungo"||this._latestRequestFor===t.id||(this._latestRequestFor=t.id,this._latestRequest=null,this._requestBackend.getEntrypointRequests(t.id,1).then(s=>{this._latestRequestFor===t.id&&(this._latestRequest=s.requests?.[0]??null)}).catch(()=>{this._latestRequestFor===t.id&&(this._latestRequest=null)}))}_resetForm(){this._name="",this._endpoint="",this._tunnelId="",this._peer="",this._p2p=!1,this._formId="",this._showTransportDetail=!1,this._protocol="tcp",this._keepalive=!0,this._net="",this._mtu=0,this._deviceName="",this._routes="",this._dns="",this._rules="",this._udp=!0,this._rulesSearch="",this._newRule="",this._upstreamAddr="",this._upstreamTransport="tcp",this._upstreamServerName="",this._upstreamInsecure=!1,this._upstreamPath="",this._upstreamUsername="",this._upstreamPassword="",this._upstreamHasPassword=!1,this._upstreamAdvancedOpen=!1,this._rulesEditorOpen=!1,this._rulesDraft="",this._rulesEditorTrigger=null,this._shareLAN="",this._shareMode="auto",this._direct=!1}get _wantP2P(){return this.entrypointType!=="tungo"||this._p2p}_toggleP2P(){this._p2p=!this._p2p}_populateForm(t){this._name=t.name,this._endpoint=t.entrypoint,this._tunnelId=t.id??"",this._peer=t.options?.peer??"",this._p2p=this.entrypointType==="tun"?!0:!!this._peer,this._formId!==t.id&&(this._formId=t.id??"",this._showTransportDetail=!1),this._protocol=t.options?.protocol==="udp"?"udp":"tcp",this._keepalive=t.options?.keepalive??!0,this._net=t.options?.net??"",this._mtu=t.options?.mtu??0,this._deviceName=t.options?.device_name??"",this._routes=t.options?.routes??"",this._dns=t.options?.dns??"",this._rules=(t.options?.rules??[]).join(`
`),this._udp=t.options?.udp!==!1,this._shareLAN=t.options?.share_lan??"",this._shareMode=t.options?.share_mode||"auto",this._direct=t.options?.direct===!0;const s=t.options?.upstream;this._upstreamAddr=s?.addr??"",this._upstreamTransport=s?.transport||"tcp",this._upstreamServerName=s?.server_name??"",this._upstreamInsecure=s?.insecure===!0,this._upstreamPath=s?.path??"",this._upstreamUsername=s?.username??"",this._upstreamHasPassword=s?.has_password===!0,this._upstreamPassword=""}_ruleLines(){return this._rules.split(`
`).map((t,s)=>({line:s,value:t.trim()})).filter(t=>t.value!=="")}_ruleCountLabel(t=this._rules){const s=t.split(`
`).map(l=>l.trim()).filter(Boolean).length;return s?e("rulesCount",{n:s}):e("rulesEmptyDirect")}_matchingRules(){const t=this._rulesSearch.trim().toLocaleLowerCase();return t?this._ruleLines().filter(s=>s.value.toLocaleLowerCase().includes(t)).slice(0,50):[]}_removeRule(t){const s=this._rules.split(`
`);s.splice(t,1),this._rules=s.join(`
`)}_addRule(){const t=this._newRule.trim();if(!t||this._ruleLines().some(l=>l.value===t)){this._newRule="";return}const s=this._rules.trimEnd();this._rules=s?`${s}
${t}`:t,this._newRule=""}_openRulesEditor(t){this._rulesEditorTrigger=t.currentTarget,this._rulesDraft=this._rules,this._rulesEditorOpen=!0}_closeRulesEditor(t){t&&(this._rules=this._rulesDraft),this._rulesEditorOpen=!1}_setRulesBackgroundInert(t){this.renderRoot.querySelector("app-scaffold")?.toggleAttribute("inert",t)}_handleRulesEditorKeydown(t){if(t.key==="Escape"){t.preventDefault(),this._closeRulesEditor(!1);return}if(t.key!=="Tab")return;const s=this.renderRoot.querySelector(".rules-editor-panel");if(!s)return;const l=Array.from(s.querySelectorAll('textarea:not([disabled]), input:not([disabled]), button:not([disabled]), [tabindex]:not([tabindex="-1"])'));if(!l.length)return;const d=s.getRootNode().activeElement,u=l[0],i=l[l.length-1];t.shiftKey&&d===u?(t.preventDefault(),i.focus()):!t.shiftKey&&d===i&&(t.preventDefault(),u.focus())}_renderTransport(t){if(t.status!=="running")return h;const s=L(t.peer_transport);return s?a`
      <div class="info-row">
        <span class="info-label">${e("p2pTransport")}</span>
        <span class="info-value text transport-value">
          <span class="peer-badge ${s.tone}" title=${s.hint}>
            ${p(s.icon)}<span>${s.label}</span>
          </span>
          ${(t.peer_rtt_live??t.peer_kcp_live)&&(t.peer_rtt_ms??0)>0?a`<span class="peer-rtt" title="${e("peersRTTHint")} · ${t.peer_transport??""}">${t.peer_rtt_ms}ms</span>`:h}
          <button class="detail-btn" title=${e("p2pTransportDetail")}
            aria-label=${e("p2pTransportDetail")} aria-expanded=${this._showTransportDetail?"true":"false"}
            @click=${()=>{this._showTransportDetail=!this._showTransportDetail}}>
            ${p("info")}
          </button>
        </span>
      </div>
      ${this._showTransportDetail?a`
          <div class="info-row detail-row">
            <span class="info-label"></span>
            <span class="info-value text detail-text">
              ${s.lead}${s.why?` · ${s.why}`:` · ${e("p2pTransportHint")}`}
            </span>
          </div>
          <!-- The round trip behind the inline number, in full. QUIC reports
               only the RTT; the KCP-only retransmit timeout and variance stay
               with a live KCP session so QUIC is not shown a false zero. -->
          ${(t.peer_rtt_live??t.peer_kcp_live)&&(t.peer_rtt_ms??0)>0?a`
              <div class="info-row detail-row">
                <span class="info-label">${e("peersDiagRTT")}</span>
                <span class="info-value text detail-text">${t.peer_rtt_ms}ms</span>
              </div>
            `:h}
          ${t.peer_kcp_live?a`
              <div class="info-row detail-row">
                <span class="info-label">${e("peersDiagRTO")}</span>
                <span class="info-value text detail-text">${t.peer_rto_ms??0}ms</span>
              </div>
              <div class="info-row detail-row">
                <span class="info-label">${e("peersDiagRTTVar")}</span>
                <span class="info-value text detail-text">${t.peer_rttvar_ms??0}ms</span>
              </div>
            `:h}
        `:h}
    `:h}_navigate(t){window.history.pushState({},"",t),window.dispatchEvent(new PopStateEvent("popstate"))}_latestEventLine(t){const s=(t??[])[0];if(!s)return e("eventsEntryDesc");const l=s.count||1;return l>1?`${s.message} ×${l}`:s.message}_latestRequestLine(){const t=this._latestRequest;return t?e("requestsEntryLatest",{time:z(Date.parse(t.time)),destination:U(t),route:t.tunneled?e("requestsTunnel"):e("requestsDirect")}):e("requestsEntryDesc")}_hubNoReflow(t){for(const s of t??[]){if(s.message.includes("uplink without downlink"))return!0;if(s.message.includes("downlink recovered"))return!1}return!1}_enterEdit(){this._entrypoint&&(this._populateForm(this._entrypoint),this.mode="edit")}_handleBack(){if(this.mode==="edit"&&this.entrypointId){this.mode="view",this._navigate(`/entrypoint/${this.entrypointType}/${this.entrypointId}`);return}this._navigate("/")}_showSnackbar(t){this._snackbar=t,setTimeout(()=>{this._snackbar="",this.requestUpdate()},2500)}get _usesDevice(){return this.entrypointType==="tun"||this.entrypointType==="tungo"}async _handleSave(){if(!this._name.trim()){this._showSnackbar(e("requiredField"));return}if(this._wantP2P&&!this._peer.trim()){this._showSnackbar(`${e("entrypointPeerKey")}: ${e("requiredField")}`);return}if(!this._wantP2P&&!this._upstreamAddr.trim()){this._showSnackbar(`${e("fieldUpstreamAddr")}: ${e("requiredField")}`);return}if(this._usesDevice){const t=y(this.entrypointId);if(t){this._showSnackbar(`${e("tunDeviceBusy")}: ${t.name}`);return}if(!await $(this._net.trim(),this._routes.trim(),this._mtu||0,this._dns.trim())){this._showSnackbar(e("vpnNotReady"));return}}this._saving=!0;try{const t={name:this._name.trim(),type:this.entrypointType,endpoint:this._usesDevice?"":this._endpoint.trim(),id:this._tunnelId.trim()||void 0,peer:this._wantP2P&&this._peer.trim()||void 0,protocol:this.entrypointType==="p2p"?this._protocol:void 0,keepalive:this.entrypointType==="p2p"&&this._protocol==="udp"?this._keepalive:void 0,net:this._usesDevice&&this._net.trim()||void 0,mtu:this._usesDevice&&this._mtu||void 0,device_name:this._usesDevice&&this._deviceName.trim()||void 0,routes:this._usesDevice&&this._routes.trim()||void 0,dns:this._usesDevice&&this._dns.trim()||void 0,share_lan:this.entrypointType==="tun"&&this._shareLAN.trim()||void 0,share_mode:this.entrypointType==="tun"&&this._shareMode||void 0,direct:this.entrypointType==="tun"?this._direct:void 0,rules:this.entrypointType==="tungo"?this._rules.split(`
`).map(s=>s.trim()).filter(Boolean):void 0,udp:this.entrypointType==="tungo"?this._udp:void 0,upstream:!this._wantP2P&&this._upstreamAddr.trim()?{addr:this._upstreamAddr.trim(),transport:this._upstreamTransport||"tcp",server_name:this._upstreamServerName.trim()||void 0,insecure:this._upstreamInsecure||void 0,path:this._upstreamPath.trim()||void 0,username:this._upstreamUsername.trim()||void 0,password:this._upstreamPassword?this._upstreamPassword:void 0}:void 0};this.mode==="create"?(await m(()=>import("./index-CpDA0BgI.js").then(s=>s.I),__vite__mapDeps([0,1])).then(s=>s.create(t)),this._showSnackbar(e("saved")),this._navigate("/")):(await m(()=>import("./index-CpDA0BgI.js").then(s=>s.I),__vite__mapDeps([0,1])).then(s=>s.update(this.entrypointId,t)),this._showSnackbar(e("saved")),this.mode="view",await f())}catch(t){const s=t instanceof Error?t.message:"";this._showSnackbar(`${e("saveFailed")}${s?": "+s:""}`)}this._saving=!1}async _handleDelete(){this._showDeleteDialog=!1;try{await R(this.entrypointId),this._showSnackbar(e("deleted")),this._navigate("/")}catch{this._showSnackbar(e("deleteFailed"))}}async _handleStart(){if(this._usesDevice){const t=y(this.entrypointId);if(t){this._showSnackbar(`${e("tunDeviceBusy")}: ${t.name}`);return}const s=this._entrypoint?.options;if(!await $(s?.net??"",s?.routes??"",s?.mtu??0,s?.dns??"")){this._showSnackbar(e("vpnNotReady"));return}}try{await P(this.entrypointId),this._showSnackbar(e("started"))}catch(t){const s=t instanceof Error?t.message:"";this._showSnackbar(`${e("startFailed")}${s?": "+s:""}`)}}async _handleStop(){try{await S(this.entrypointId),this._showSnackbar(e("stopped"))}catch{this._showSnackbar(e("stopFailed"))}}async _handleCopy(t){await O(t),this._showSnackbar(e("copiedToClipboard"))}_handleResetStats(t){this._resetKind=t,this._showResetDialog=!0}async _doResetStats(){this._showResetDialog=!1;try{await A(this.entrypointId,this._resetKind),this._entrypoint&&E(this.entrypointId,this._entrypoint.stats),this._showSnackbar(e("saved"))}catch{this._showSnackbar(e("saveFailed"))}}_cycleOption(t,s){const l=s.indexOf(t);return s[(l+1)%s.length]}_shareModeLabel(t){switch(t){case"kernel":return e("shareModeKernel");case"userspace":return e("shareModeUserspace");default:return e("shareModeAuto")}}render(){const t=this._entrypoint,s=t?t.stats:null,l=t?.options?.peer??"",d=t?.options?.rules??[],u=this._matchingRules();return a`
      <app-scaffold>
        <div slot="appBar" style="display:flex;align-items:center;gap:8px;">
          <button class="back-btn" @click=${()=>this._handleBack()}>
            ${p("chevron-left")}
          </button>
          <span class="page-title">${p(C(this.entrypointType))}</span>

          ${this.mode==="view"&&t?a`
              ${t.status==="running"?a`<button class="pill-btn danger appbar-action" @click=${()=>this._handleStop()}>
                  ■ ${e("btnStop")}
                </button>`:a`<button class="pill-btn primary appbar-action" @click=${()=>this._handleStart()}>
                  ▶ ${e("btnStart")}
                </button>`}
            `:a`
              <button class="pill-btn primary appbar-action" ?disabled=${this._saving} @click=${()=>this._handleSave()}>
                ${p("check")} ${e("btnSave")}
              </button>
            `}
        </div>

        <!-- ── VIEW MODE ───────────────────────────────────────────── -->
        ${this.mode==="view"&&t?a`
            <div class="status-banner ${t.status}">
              <span class="status-dot-mini"></span>
              ${t.status==="running"?e("statusRunning"):t.status==="error"?e("statusError"):e("statusStopped")}
              ${t.error?a` — ${t.error}`:""}
              <span class="status-spacer"></span>
            </div>
            <!-- Running yet one-way: uplink without downlink, still on. The
                 events derive it (see _hubNoReflow), so the banner survives
                 the instantaneous rates flickering and clears on recovery. -->
            ${this.entrypointType==="tun"&&t.status==="running"&&this._hubNoReflow(t.events)?a`
                <div class="status-banner degraded" @click=${()=>this._navigate(`/entrypoint/${this.entrypointType}/${this.entrypointId}/events`)}>
                  <span class="status-dot-mini"></span>
                  <div style="flex:1;">
                    <div>${e("hubNoReflowTitle")}</div>
                    <div class="degraded-hint">${e("hubNoReflowHint")}</div>
                  </div>
                  <span style="color:var(--text-muted);">&rarr;</span>
                </div>
              `:h}
            ${this.entrypointType==="tun"&&t.status==="running"&&t.peer_transport==="server-unreachable"?a`
                <div class="status-banner degraded">
                  <span class="status-dot-mini"></span>
                  <div style="flex:1;">
                    <div>${e("serverUnreachableTitle")}</div>
                    <div class="degraded-hint">${e("serverUnreachableHint")}</div>
                  </div>
                </div>
              `:h}

            <div class="section">
              <div class="card">
                <div class="info-row">
                  <span class="info-label">${e("fieldName")}</span>
                  <span class="info-value text">${t.name}</span>
                </div>
                <div class="info-row">
                  <span class="info-label">${e("fieldCreated")}</span>
                  <span class="info-value text">${q(t.created_at)}</span>
                </div>
                ${this.entrypointType==="p2p"||this._usesDevice?"":a`
                <div class="info-row">
                  <span class="info-label">${e("fieldTunnelId")}</span>
                  <span class="info-value uuid">${t.id??"—"}</span>
                  ${t.id?a`<button class="copy-btn-mini" @click=${()=>this._handleCopy(t.id)}>
                      ${p("copy")}
                    </button>`:""}
                </div>`}
                <div class="info-row">
                  <span class="info-label">${this._usesDevice?e("fieldNet"):e("fieldBindAddress")}</span>
                  <span class="info-value">${t.entrypoint}</span>
                </div>
                ${this._usesDevice?a`
                    ${t.options?.mtu?a`<div class="info-row"><span class="info-label">${e("fieldMTU")}</span><span class="info-value text">${t.options.mtu}</span></div>`:""}
                    ${t.options?.device_name?a`<div class="info-row"><span class="info-label">${e("fieldDeviceName")}</span><span class="info-value text">${t.options.device_name}</span></div>`:""}
                    <!-- What this spoke asked to share, and what its hub
                         actually approved: the two are not the same value, and
                         only the second reaches the hub's peers. A hub that
                         approved nothing has no routes row at all. A tungo split
                         shares nothing at all, so neither row is its business. -->
                    ${this.entrypointType==="tun"&&t.options?.share_lan?a`<div class="info-row"><span class="info-label">${e("fieldShareLAN")}</span><span class="info-value text">${t.options.share_lan}</span></div>`:""}
                    ${this.entrypointType==="tun"?a`
                    <div class="info-row">
                      <span class="info-label">${e("fieldDirect")}</span>
                      <span class="info-value text">${t.options?.direct?e("directOn"):e("directOff")}</span>
                    </div>
                    ${t.lan_routes?.length?a`<div class="info-row"><span class="info-label">${e("fieldLANRoutes")}</span><span class="info-value text">${t.lan_routes.join(", ")}</span></div>`:""}`:""}
                    ${t.options?.routes?a`<div class="info-row"><span class="info-label">${e("fieldRoutes")}</span><span class="info-value text">${t.options.routes}</span></div>`:""}
                    ${t.options?.dns?a`<div class="info-row"><span class="info-label">${e("fieldDNS")}</span><span class="info-value text">${t.options.dns}</span></div>`:""}
                    <!-- A split without a peer exits through this relay server.
                         The password is never shown; nothing to show for it. -->
                    ${this.entrypointType==="tungo"&&!l&&t.options?.upstream?.addr?a`<div class="info-row">
                          <span class="info-label">${e("fieldUpstreamAddr")}</span>
                          <span class="info-value text">${t.options.upstream.addr} · ${(t.options.upstream.transport||"tcp").toUpperCase()}</span>
                        </div>`:""}
                    <!-- The split itself. An empty list is a working split
                         (everything direct), so it is shown rather than
                         hidden as "not configured". -->
                    ${this.entrypointType==="tungo"?a`
                        <div class="info-row">
                          <span class="info-label">${e("fieldUDP")}</span>
                          <span class="info-value text">${t.options?.udp===!1?e("directOff"):e("directOn")}</span>
                        </div>
                        <div class="info-row">
                          <span class="info-label">${e("fieldRules")}</span>
                          <span class="info-value text">
                            ${d.length===0?e("rulesEmptyDirect"):d.length<=8?d.join(", "):e("rulesCount",{n:d.length})}
                          </span>
                        </div>
                        ${d.length>8?a`
                            <details class="rules-disclosure">
                              <summary>
                                <span class="rules-show">${e("rulesShowAll",{n:d.length})}</span>
                                <span class="rules-hide">${e("rulesHideAll",{n:d.length})}</span>
                              </summary>
                              <pre class="rules-pre" role="region" tabindex="0" aria-label=${e("fieldRules")}>${d.join(`
`)}</pre>
                            </details>
                          `:h}
                      `:""}
                    ${l?a`<div class="info-row">
                          <span class="info-label">${e("entrypointPeerKey")}</span>
                          <span class="info-value ${this._showPeer?"":"masked"}">${this._showPeer?l:b(l)}</span>
                          <button class="copy-btn-mini" @click=${()=>this._handleCopy(l)}>
                            ${p("copy")}
                          </button>
                          <button class="copy-btn-mini" title="${this._showPeer?e("hideKey"):e("revealKey")}"
                            @click=${()=>{this._showPeer=!this._showPeer}}>
                            ${p(this._showPeer?"eye-off":"eye")}
                          </button>
                        </div>
                        ${this._renderTransport(t)}
                        <div class="p2p-hint">${this.entrypointType==="tun"?e("tunPeerHint"):e("tungoPeerHint")}</div>`:""}
                  `:this.entrypointType==="p2p"?a`
                    <div class="info-row">
                      <span class="info-label">${e("entrypointPeerKey")}</span>
                      <span class="info-value ${this._showPeer?"":"masked"}">${this._showPeer?l:b(l)}</span>
                      ${l?a`<button class="copy-btn-mini" @click=${()=>this._handleCopy(l)}>
                          ${p("copy")}
                        </button>
                        <button class="copy-btn-mini" title="${this._showPeer?e("hideKey"):e("revealKey")}"
                          @click=${()=>{this._showPeer=!this._showPeer}}>
                          ${p(this._showPeer?"eye-off":"eye")}
                        </button>`:""}
                    </div>
                    ${this._renderTransport(t)}
                    <div class="info-row">
                      <span class="info-label">${e("fieldProtocol")}</span>
                      <span class="info-value text">
                        ${(t.options?.protocol==="udp"?"udp":"tcp").toUpperCase()}
                      </span>
                    </div>
                    <div class="p2p-hint">${e("p2pEntryHint")}</div>
                  `:""}
              </div>

              <!-- Stats grid -->
              ${s?a`
                  <div class="stats-grid">
                    <div class="stat-box">
                      <div class="stat-label">${e("statTotalConns")} <span class="stat-reset-mini" @click=${()=>this._handleResetStats("conns")} title="${e("btnResetStats")}">${p("rotate-cw")}</span></div>
                      <div class="stat-value">${v(s.total_conns)}</div>
                      <div class="stat-rate">${v(s.current_conns)} active · ${s.request_rate.toFixed(2)} conns/s</div>
                    </div>
                    <div class="stat-box">
                      <div class="stat-label">${e("statTotalErrors")} <span class="stat-reset-mini" @click=${()=>this._handleResetStats("errors")} title="${e("btnResetStats")}">${p("rotate-cw")}</span></div>
                      <div class="stat-value">${v(s.total_errs)}</div>
                    </div>
                    <div class="stat-box">
                      <div class="stat-label">${e("p2pColDown")} <span class="stat-reset-mini" @click=${()=>this._handleResetStats("output")} title="${e("btnResetOutput")}">${p("rotate-cw")}</span></div>
                      <div class="stat-value">${_(s.output_bytes)}</div>
                      <div class="stat-rate">${g(s.output_rate_bytes)}</div>
                    </div>
                    <div class="stat-box">
                      <div class="stat-label">${e("p2pColUp")} <span class="stat-reset-mini" @click=${()=>this._handleResetStats("input")} title="${e("btnResetInput")}">${p("rotate-cw")}</span></div>
                      <div class="stat-value">${_(s.input_bytes)}</div>
                      <div class="stat-rate">${g(s.input_rate_bytes)}</div>
                    </div>
                  </div>
                `:""}
            </div>

            ${this.mode==="view"&&t&&this.entrypointType==="tungo"?a`
                <div class="section">
                  <a class="entry-card requests-entry"
                    href=${`/entrypoint/${this.entrypointType}/${this.entrypointId}/requests`}
                    @click=${i=>{i.preventDefault(),this._navigate(`/entrypoint/${this.entrypointType}/${this.entrypointId}/requests`)}}>
                    <span class="entry-icon" aria-hidden="true">${p("branch")}</span>
                    <span class="entry-copy">
                      <span class="entry-title">${e("requestsEntryTitle")}</span>
                      <span class="entry-desc">${this._latestRequestLine()}</span>
                    </span>
                    <span class="entry-chevron" aria-hidden="true">${p("chevron-right")}</span>
                  </a>
                </div>
              `:h}

            ${this.mode==="view"&&this._entrypoint&&this.entrypointType==="tun"?a`
                <div class="section">
                  <div class="card" style="padding:0;">
                    <div style="display:flex;align-items:center;gap:12px;padding:14px 16px;cursor:pointer;"
                      @click=${()=>this._navigate(`/entrypoint/${this.entrypointType}/${this.entrypointId}/peers`)}>
                      <span style="color:var(--accent);">${p("users")}</span>
                      <div style="flex:1;">
                        <div style="font-size:var(--font-sm);font-weight:600;">${e("entrypointPeersTitle")}</div>
                        <div style="font-size:var(--font-sm);color:var(--text-muted);">
                          ${this._entrypoint.options?.blocked_peers?.length?e("entrypointPeersBlockedCount",{n:this._entrypoint.options.blocked_peers.length}):e("entrypointPeersDesc")}
                        </div>
                      </div>
                      <span style="color:var(--text-muted);">&rarr;</span>
                    </div>
                  </div>
                </div>
              `:h}

            ${this.mode==="view"&&this._entrypoint?a`
                <div class="section">
                  <a class="entry-card"
                    href=${`/entrypoint/${this.entrypointType}/${this.entrypointId}/events`}
                    @click=${i=>{i.preventDefault(),this._navigate(`/entrypoint/${this.entrypointType}/${this.entrypointId}/events`)}}>
                    <span class="entry-icon" aria-hidden="true">${p("activity")}</span>
                    <span class="entry-copy">
                      <span class="entry-title">${e("eventsEntryTitle")}</span>
                      <span class="entry-desc">${this._latestEventLine(this._entrypoint.events)}</span>
                    </span>
                    <span class="entry-chevron" aria-hidden="true">${p("chevron-right")}</span>
                  </a>
                </div>
              `:h}

            <div class="section">
              <button class="btn-edit-bottom" @click=${()=>this._enterEdit()}>
                ${p("edit")} ${e("btnEdit")}
              </button>
            </div>
          `:""}

        <!-- ── EDIT / CREATE MODE ──────────────────────────────────── -->
        ${this.mode!=="view"?a`
            <div class="section">
              <div class="card" style="padding:16px;">
                <!-- What a device entrypoint is and what it needs, before the
                     fields it implies: the device is the one thing here that can
                     make the save fail. -->
                ${this._usesDevice?a`
                    <div class="p2p-hint warn">${e("tunPrivilegeHint")}</div>
                    <div class="p2p-hint">${this.entrypointType==="tun"?e("tunPeerHint"):e("tungoPeerHint")}</div>
                  `:""}

                <!-- A p2p or device entrypoint has no tunnel id to route by. -->
                ${this.entrypointType==="p2p"||this._usesDevice?"":a`
                <div class="form-group">
                  <label class="form-label">${e("fieldTunnelId")}</label>
                  <input class="form-input"
                    ?readonly=${this.mode==="edit"}
                    .value=${this._tunnelId}
                    placeholder="${e("tunnelIdPlaceholder")}"
                    @input=${i=>{this._tunnelId=i.target.value}}>
                </div>`}

                <div class="form-group">
                  <label class="form-label">${e("fieldName")}</label>
                  <input class="form-input" .value=${this._name} placeholder="${e("entrypointNamePlaceholder")}"
                    @input=${i=>{this._name=i.target.value}}>
                </div>

                ${this._usesDevice?a`
                    <div class="form-group">
                      <label class="form-label">${e("fieldNet")}</label>
                      <input class="form-input" .value=${this._net} placeholder="10.10.0.2/24"
                        @input=${i=>{this._net=i.target.value}}>
                      <!-- What makes the two ends agree. The hub's assignment
                           lives on the hub's own peers page, which this page has
                           no view of — it knows only the net being typed here and
                           the hub's key — so the hint points there rather than
                           restating a subnet it cannot know. A tungo split's
                           address is not assigned by anyone: its peer is a p2p
                           tunnel, not a tun hub. -->
                      ${this.entrypointType==="tun"?a`<div class="p2p-hint">${e("tunNetMatchesHub")}</div>`:""}
                    </div>
                    <!-- A split has two mutually exclusive exits, so it picks
                         one first: a p2p peer's tunnel, or a relay server dialled
                         directly. The switch is off by default (a new split dials
                         what the operator configures) and follows the saved
                         object when one is loaded. A tun hub and a p2p entrypoint
                         always dial a peer key and show no switch. -->
                    ${this.entrypointType==="tungo"?a`
                    <div class="switch-row">
                      <span class="switch-label">${e("fieldUseP2P")}</span>
                      <div class="switch ${this._p2p?"on":""}" @click=${this._toggleP2P}>
                        <div class="switch-knob"></div>
                      </div>
                    </div>
                    <div class="p2p-hint">${this._p2p?e("p2pModeHint"):e("directModeHint")}</div>
                    <div class="switch-row">
                      <span class="switch-label">${e("fieldUDP")}</span>
                      <div class="switch ${this._udp?"on":""}" @click=${()=>{this._udp=!this._udp}}>
                        <div class="switch-knob"></div>
                      </div>
                    </div>
                    <div class="p2p-hint">${e("fieldUDPHint")}</div>`:""}
                    ${this._wantP2P?a`
                    <!-- The peer this device dials: the hub's key for a tun
                         spoke, the other end's key for a split riding p2p. -->
                    <div class="form-group">
                      <label class="form-label">
                        ${e("entrypointPeerKey")}<span class="required-mark" title="${e("requiredField")}">*</span>
                      </label>
                      <input class="form-input" .value=${this._peer} placeholder="${e("peersKeyPlaceholder")}"
                        @input=${i=>{this._peer=i.target.value}}>
                      ${this.entrypointType==="tungo"?a`<div class="p2p-hint">${e("upstreamP2PNote")}</div>`:""}
                    </div>`:a`
                    <!-- The split's direct exit: a relay server. -->
                    <div class="form-group">
                      <label class="form-label">${e("fieldUpstreamAddr")}</label>
                      <input class="form-input" .value=${this._upstreamAddr} placeholder="${e("upstreamAddrPlaceholder")}"
                        @input=${i=>{this._upstreamAddr=i.target.value}}>
                      <div class="p2p-hint">${e("upstreamHint")}</div>
                    </div>
                    <div class="form-group">
                      <label class="form-label">${e("fieldUpstreamTransport")}</label>
                      <select class="form-input" .value=${this._upstreamTransport}
                        @change=${i=>{this._upstreamTransport=i.target.value}}>
                        ${["tcp","tls","ws","wss"].map(i=>a`
                          <option value=${i} ?selected=${this._upstreamTransport===i}>${i}</option>
                        `)}
                      </select>
                    </div>
                    <details class="rules-disclosure" ?open=${this._upstreamAdvancedOpen}
                      @toggle=${i=>{this._upstreamAdvancedOpen=i.target.open}}>
                      <summary>
                        <span class="rules-show">${e("upstreamAdvanced")}</span>
                        <span class="rules-hide">${e("upstreamAdvanced")}</span>
                      </summary>
                      <div class="form-group">
                        <label class="form-label">${e("fieldUpstreamServerName")}</label>
                        <input class="form-input" .value=${this._upstreamServerName} placeholder="${e("upstreamServerNamePlaceholder")}"
                          @input=${i=>{this._upstreamServerName=i.target.value}}>
                      </div>
                      ${this._upstreamTransport==="ws"||this._upstreamTransport==="wss"?a`
                      <div class="form-group">
                        <label class="form-label">${e("fieldUpstreamPath")}</label>
                        <input class="form-input" .value=${this._upstreamPath} placeholder="/ws"
                          @input=${i=>{this._upstreamPath=i.target.value}}>
                      </div>`:""}
                      ${this._upstreamTransport==="tls"||this._upstreamTransport==="wss"?a`
                      <div class="switch-row">
                        <span class="switch-label">${e("fieldUpstreamInsecure")}</span>
                        <div class="switch ${this._upstreamInsecure?"on":""}"
                          @click=${()=>{this._upstreamInsecure=!this._upstreamInsecure}}>
                          <div class="switch-knob"></div>
                        </div>
                      </div>`:""}
                      <div class="form-group">
                        <label class="form-label">${e("fieldUpstreamUsername")}</label>
                        <input class="form-input" .value=${this._upstreamUsername} autocomplete="off"
                          @input=${i=>{this._upstreamUsername=i.target.value}}>
                      </div>
                      <div class="form-group">
                        <label class="form-label">${e("fieldUpstreamPassword")}</label>
                        <input class="form-input" type="password" .value=${this._upstreamPassword}
                          autocomplete="new-password"
                          placeholder="${this._upstreamHasPassword?e("upstreamPasswordKeep"):""}"
                          @input=${i=>{this._upstreamPassword=i.target.value}}>
                      </div>
                    </details>`}
                    <div class="form-group">
                      <label class="form-label">${e("fieldMTU")}</label>
                      <input class="form-input" type="number" .value=${this._mtu?String(this._mtu):""} placeholder="1300"
                        @input=${i=>{this._mtu=parseInt(i.target.value,10)||0}}>
                    </div>
                    <div class="form-group">
                      <label class="form-label">${e("fieldDeviceName")}</label>
                      <input class="form-input" .value=${this._deviceName} placeholder="wisper0"
                        @input=${i=>{this._deviceName=i.target.value}}>
                      <div class="p2p-hint">${e("fieldDeviceNameHint")}</div>
                    </div>
                    <div class="form-group">
                      <label class="form-label">${e("fieldRoutes")}</label>
                      <!-- The split's safe default is both catch-alls: a
                           v4-only list leaves every IPv6 flow on the phone's
                           own network, around the split. An empty field gets
                           that default; an explicit list, even one catch-all
                           alone, is stored exactly as written. -->
                      <input class="form-input" .value=${this._routes}
                        placeholder="${this.entrypointType==="tungo"?"0.0.0.0/0, ::/0":"0.0.0.0/0"}"
                        @input=${i=>{this._routes=i.target.value}}>
                      <!-- A split has no hub subnet to fall back to: what it
                           carries is decided by the rules below, not by the
                           net it was assigned. -->
                      <div class="p2p-hint">${e(this.entrypointType==="tungo"?"fieldTungoRoutesHint":"fieldRoutesHint")}</div>
                    </div>
                    <div class="form-group">
                      <label class="form-label">${e("fieldDNS")}</label>
                      <!-- A tun spoke asks its hub (10.10.0.1); a split has no
                           hub DNS, so its example is the home gateway whose
                           split DNS answers the listed names. -->
                      <input class="form-input" .value=${this._dns}
                        placeholder="${this.entrypointType==="tungo"?"192.168.100.100":"10.10.0.1"}"
                        @input=${i=>{this._dns=i.target.value}}>
                    </div>
                    ${this.entrypointType==="tungo"?a`
                    <!-- The split: one destination per line, because the list is
                         read and edited as a list of hosts, not as a sentence.
                         Listed traffic rides the tunnel to the peer above; the
                         rest leaves through this device's own network. -->
                    <div class="form-group">
                      <label class="form-label">${e("fieldRules")}</label>
                      <div class="rules-editor-header">
                        <span class="rules-count">${this._ruleCountLabel()}</span>
                        <button type="button" class="rules-link-btn" @click=${()=>{this._rules=`0.0.0.0/0
::/0`}}>
                          ${e("rulesAllTraffic")}
                        </button>
                        <button type="button" class="rules-link-btn" @click=${this._openRulesEditor}>
                          ${e("rulesEditAll")}
                        </button>
                      </div>
                      <label class="rules-control-label" for="rules-search">${e("rulesSearchLabel")}</label>
                      <search>
                        <input id="rules-search" name="q" type="search" class="form-input"
                          .value=${this._rulesSearch} placeholder=${e("rulesSearchPlaceholder")}
                          @input=${i=>{this._rulesSearch=i.target.value}}>
                      </search>
                      ${this._rulesSearch.trim()?a`
                          <ul class="rules-match-list" aria-label=${e("rulesSearchLabel")}>
                            ${u.map(i=>a`
                              <li class="rules-match">
                                <span class="rules-match-text">${i.value}</span>
                                <button type="button" class="rules-remove-btn"
                                  aria-label=${e("rulesRemove",{rule:i.value})}
                                  title=${e("rulesRemove",{rule:i.value})}
                                  @click=${()=>this._removeRule(i.line)}>✕</button>
                              </li>
                            `)}
                          </ul>
                          ${u.length===0?a`<div class="rules-no-matches">${e("rulesNoMatches")}</div>`:h}
                        `:h}
                      <form @submit=${i=>{i.preventDefault(),this._addRule()}}>
                        <label class="rules-control-label" for="rules-add">${e("rulesAddLabel")}</label>
                        <div class="rules-add-row">
                          <input id="rules-add" name="rule" class="form-input"
                            .value=${this._newRule} placeholder=${e("rulesAddPlaceholder")}
                            @input=${i=>{this._newRule=i.target.value}}>
                          <button type="submit" class="pill-btn primary rules-add-btn">${e("rulesAdd")}</button>
                        </div>
                      </form>
                      <div class="p2p-hint">${e("fieldRulesHint")}</div>
                    </div>`:""}
                    ${this.entrypointType==="tun"?a`
                    <!-- LAN sharing, last: the subnets of this node's own LAN the
                         hub may let its peers reach, and the backend that runs
                         them. Opt-in and decided by the hub (its peers page shows
                         what was approved), so a spoke that shares nothing never
                         has to read it. -->
                    <div class="form-group">
                      <label class="form-label">${e("fieldShareLAN")}</label>
                      <input class="form-input" .value=${this._shareLAN} placeholder="192.168.1.0/24"
                        @input=${i=>{this._shareLAN=i.target.value}}>
                      <div class="p2p-hint">${e("fieldShareLANHint")}</div>
                    </div>
                    <div class="switch-row" @click=${()=>{this._shareMode=this._cycleOption(this._shareMode,[...r.SHARE_MODES]),this.requestUpdate()}}>
                      <span class="switch-label">${e("fieldShareMode")}</span>
                      <span class="protocol-value">
                        ${this._shareModeLabel(this._shareMode)}
                        ${p("chevron-right")}
                      </span>
                    </div>
                    <div class="p2p-hint">${e("fieldShareModeHint")}</div>
                    <div class="switch-row">
                      <span class="switch-label">${e("fieldDirect")}</span>
                      <div class="switch ${this._direct?"on":""}"
                        @click=${()=>{this._direct=!this._direct}}>
                        <div class="switch-knob"></div>
                      </div>
                    </div>
                    <div class="p2p-hint">${e("fieldDirectHint")}</div>`:""}
                  `:a`
                <div class="form-group">
                  <label class="form-label">${e("fieldBindAddress")}</label>
                  <input class="form-input" .value=${this._endpoint} placeholder="0.0.0.0:9090"
                    @input=${i=>{this._endpoint=i.target.value}}>
                </div>`}

                <!-- The peer key and the controls only a p2p entrypoint has. A
                     device entrypoint's key sits above, with the device it
                     dials from. -->
                ${this.entrypointType==="p2p"?a`
                    <div class="form-group">
                      <label class="form-label">
                        ${e("entrypointPeerKey")}<span class="required-mark" title="${e("requiredField")}">*</span>
                      </label>
                      <input class="form-input" .value=${this._peer} placeholder="${e("peersKeyPlaceholder")}"
                        @input=${i=>{this._peer=i.target.value}}>
                    </div>
                    <!-- No keepalive, no ttl: this entrypoint reaches its hub
                         over p2p and nothing else, the handshake that registers
                         its address is sent either way, and a hub's route table
                         has no TTL to refresh. Both controls would set values
                         nothing reads. See tunnel/entrypoint/tun.go. -->
                    <div class="switch-row" @click=${()=>{this._protocol=this._protocol==="tcp"?"udp":"tcp"}}>
                      <span class="switch-label">${e("fieldProtocol")}</span>
                      <span class="protocol-value">
                        ${this._protocol==="udp"?e("protocolUdp"):e("protocolTcp")}
                        ${p("chevron-right")}
                      </span>
                    </div>
                    ${this._protocol==="udp"?a`
                    <div class="switch-row">
                      <span class="switch-label">${e("switchKeepalive")}</span>
                      <div class="switch ${this._keepalive?"on":""}"
                        @click=${()=>{this._keepalive=!this._keepalive}}>
                        <div class="switch-knob"></div>
                      </div>
                    </div>
                    <div class="p2p-hint">${e("keepaliveHint")}</div>`:""}
                  `:""}

                ${this.mode==="edit"?a`
                    <div class="danger-zone">
                      <div class="danger-zone-label">${e("dangerZone")}</div>
                      <button class="pill-btn danger" @click=${()=>{this._showDeleteDialog=!0}}>
                        ${p("trash")} ${e("btnDelete")}
                      </button>
                    </div>
                  `:""}
              </div>
            </div>
          `:""}

        ${this._snackbar?a`<div class="toast">${this._snackbar}</div>`:""}

        ${this._showResetDialog?a`
            <div class="dialog-overlay" @click=${()=>{this._showResetDialog=!1}}>
              <div class="dialog-box" @click=${i=>i.stopPropagation()}>
                <div class="dialog-title">${e("resetStatsConfirmTitle")}</div>
                <div class="dialog-message">${e("resetStatsConfirm")}</div>
                <div class="dialog-actions">
                  <button class="dialog-btn cancel" @click=${()=>{this._showResetDialog=!1}}>
                    ${e("btnCancel")}
                  </button>
                  <button class="dialog-btn danger" @click=${()=>this._doResetStats()}>
                    ${e("btnResetStats")}
                  </button>
                </div>
              </div>
            </div>
          `:""}

        ${this._showDeleteDialog?a`
            <div class="dialog-overlay" @click=${()=>{this._showDeleteDialog=!1}}>
              <div class="dialog-box" @click=${i=>i.stopPropagation()}>
                <div class="dialog-title">${e("deleteConfirmTitle")}</div>
                <div class="dialog-message">${e("deleteConfirmMessage")}</div>
                <div class="dialog-actions">
                  <button class="dialog-btn cancel" @click=${()=>{this._showDeleteDialog=!1}}>
                    ${e("btnCancel")}
                  </button>
                  <button class="dialog-btn danger" @click=${()=>this._handleDelete()}>
                    ${e("btnDelete")}
                  </button>
                </div>
              </div>
            </div>
          `:""}
      </app-scaffold>

      ${this._rulesEditorOpen?a`
          <div class="rules-editor-overlay" @keydown=${this._handleRulesEditorKeydown}>
            <div class="rules-editor-panel" role="dialog" aria-modal="true" aria-labelledby="rules-editor-title">
              <div class="rules-editor-panel-head">
                <h2 id="rules-editor-title" class="rules-editor-title">${e("fieldRules")}</h2>
                <span class="rules-count">${this._ruleCountLabel(this._rulesDraft)}</span>
              </div>
              <textarea id="rules-bulk-editor" class="form-input rules-bulk-textarea"
                aria-label=${e("fieldRules")} spellcheck="false"
                .value=${this._rulesDraft}
                @input=${i=>{this._rulesDraft=i.target.value}}></textarea>
              <div class="rules-editor-actions">
                <button type="button" class="dialog-btn cancel" @click=${()=>this._closeRulesEditor(!1)}>
                  ${e("rulesCancel")}
                </button>
                <button type="button" class="pill-btn primary" @click=${()=>this._closeRulesEditor(!0)}>
                  ${e("rulesDone")}
                </button>
              </div>
            </div>
          </div>
        `:h}
    `}};r.SHARE_MODES=["auto","kernel","userspace"];r.styles=I`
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
  `;n([w()],r.prototype,"entrypointType",2);n([w()],r.prototype,"entrypointId",2);n([o()],r.prototype,"mode",2);n([o()],r.prototype,"_entrypoint",2);n([o()],r.prototype,"_latestRequest",2);n([o()],r.prototype,"_saving",2);n([o()],r.prototype,"_snackbar",2);n([o()],r.prototype,"_showDeleteDialog",2);n([o()],r.prototype,"_showResetDialog",2);n([o()],r.prototype,"_name",2);n([o()],r.prototype,"_endpoint",2);n([o()],r.prototype,"_tunnelId",2);n([o()],r.prototype,"_peer",2);n([o()],r.prototype,"_showPeer",2);n([o()],r.prototype,"_p2p",2);n([o()],r.prototype,"_showTransportDetail",2);n([o()],r.prototype,"_protocol",2);n([o()],r.prototype,"_keepalive",2);n([o()],r.prototype,"_net",2);n([o()],r.prototype,"_mtu",2);n([o()],r.prototype,"_deviceName",2);n([o()],r.prototype,"_routes",2);n([o()],r.prototype,"_dns",2);n([o()],r.prototype,"_rules",2);n([o()],r.prototype,"_udp",2);n([o()],r.prototype,"_rulesSearch",2);n([o()],r.prototype,"_newRule",2);n([o()],r.prototype,"_rulesEditorOpen",2);n([o()],r.prototype,"_rulesDraft",2);n([o()],r.prototype,"_shareLAN",2);n([o()],r.prototype,"_shareMode",2);n([o()],r.prototype,"_direct",2);n([o()],r.prototype,"_upstreamAddr",2);n([o()],r.prototype,"_upstreamTransport",2);n([o()],r.prototype,"_upstreamServerName",2);n([o()],r.prototype,"_upstreamInsecure",2);n([o()],r.prototype,"_upstreamPath",2);n([o()],r.prototype,"_upstreamUsername",2);n([o()],r.prototype,"_upstreamPassword",2);n([o()],r.prototype,"_upstreamHasPassword",2);n([o()],r.prototype,"_upstreamAdvancedOpen",2);r=n([N("entrypoint-detail-page")],r);export{r as EntrypointDetailPage};
