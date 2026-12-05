import{a as P,G as S,o as w,j as T,y as I,A as u,c as e,b as l,z as g,i as K,t as C}from"./index-CJgCqlYP.js";import{m as Q,r}from"./format-BLZs1IdO.js";import{i as h}from"./app-scaffold-CDGkpbL-.js";import{c as k}from"./clipboard-C3x8_sid.js";import{r as D}from"./qr-B9waFAF2.js";var q=Object.defineProperty,R=Object.getOwnPropertyDescriptor,a=(t,s,n,o)=>{for(var p=o>1?void 0:o?R(s,n):s,c=t.length-1,d;c>=0;c--)(d=t[c])&&(p=(o?d(s,n,p):d(p))||p);return o&&p&&q(s,n,p),p};const y=[{value:"system",labelKey:"settingsThemeSystem"},{value:"light",labelKey:"settingsThemeLight"},{value:"dark",labelKey:"settingsThemeDark"}],x=[{value:"en",labelKey:"settingsLangEn"},{value:"zh",labelKey:"settingsLangZh"}],$=[{value:1,labelKey:"settingsInterval1s"},{value:2,labelKey:"settingsInterval2s"},{value:3,labelKey:"settingsInterval3s"},{value:5,labelKey:"settingsInterval5s"},{value:10,labelKey:"settingsInterval10s"},{value:30,labelKey:"settingsInterval30s"}];function U(t){const s=t.trim();if(!s)return 0;const n=/(\d+(?:\.\d+)?)(ns|us|µs|ms|s|m|h)/g,o={ns:1e-9,us:1e-6,µs:1e-6,ms:.001,s:1,m:60,h:3600};let p=0,c=0,d;for(;(d=n.exec(s))!==null;){if(d.index!==c)return null;p+=Number(d[1])*o[d[2]],c=n.lastIndex}return c===s.length&&c>0?p:null}let i=class extends P{constructor(){super(...arguments),this._server="",this._entrypoint="",this._insecure=!1,this._p2pDerp="",this._p2pSecure=!0,this._p2pCaFile="",this._p2pStun="",this._p2pDirect=!0,this._p2pIPv6=!1,this._p2pMode="kcp",this._p2pAdvanced=!1,this._p2pQuicMtu="",this._p2pQuicBatch="",this._p2pQuicRelayFlush="",this._p2pQuicKeepAlive="",this._p2pQuicIdle="",this._p2pQuicHandshake="",this._p2pSmuxInterval="",this._p2pSmuxTimeout="",this._showP2PKey=!1,this._qrKey="",this._p2pTesting=!1,this._p2pTest=null,this._p2pStunTesting=!1,this._p2pStunTest=null,this._p2pPublicKey="",this._p2pRunning=!1,this._p2pTransport=null,this._showResetKeyDialog=!1,this._resettingKey=!1,this._doctor="",this._doctorLoading=!1,this._theme="system",this._lang="en",this._statsInterval=3,this._inspectorUrl="",this._inspectorConnected=!1,this._inspectorTested=!1,this._snackbar="",this._saving=!1,this._version="",this._unsubs=[],this._backend=new S,this._livenessTimer=null}connectedCallback(){super.connectedCallback();const t=w();this._server=t.server,this._entrypoint=t.entrypoint,this._insecure=t.insecure,this._p2pDerp=t.p2p?.derp||"",this._p2pSecure=t.p2p?.secure??!0,this._p2pCaFile=t.p2p?.ca_file||"",this._p2pStun=t.p2p?.stun||"",this._p2pDirect=t.p2p?.direct??!0,this._p2pIPv6=t.p2p?.ipv6??!1,this._applyP2PAdvanced(t.p2p),this._theme=t.theme,this._lang=t.lang,this._statsInterval=t.stats_interval||1,this._inspectorUrl=t.inspector_url||"",this._unsubs.push(T(()=>{const s=w();this._server=s.server,this._entrypoint=s.entrypoint,this._insecure=s.insecure,this._p2pDerp=s.p2p?.derp||"",this._p2pSecure=s.p2p?.secure??!0,this._p2pCaFile=s.p2p?.ca_file||"",this._p2pStun=s.p2p?.stun||"",this._p2pDirect=s.p2p?.direct??!0,this._p2pIPv6=s.p2p?.ipv6??!1,this._applyP2PAdvanced(s.p2p),this._theme=s.theme,this._lang=s.lang,this._statsInterval=s.stats_interval||1,this._inspectorUrl=s.inspector_url||"",this.requestUpdate(),this._fetchP2PIdentity()}),I(()=>this.requestUpdate())),this._fetchVersion(),this._fetchP2PIdentity()}async _fetchVersion(){try{const t=await this._backend.getVersion();this._version=t.version}catch{this._version=""}}async _fetchP2PIdentity(t=!1){try{const s=await this._backend.getP2PIdentity();this._p2pPublicKey=s.public_key,this._p2pRunning=s.running,this._p2pTransport=s.running?{direct:s.direct_peers,derp:s.derp_peers,attempts:s.punch_attempts,success:s.punch_success}:null}catch{if(t)return;this._p2pPublicKey="",this._p2pRunning=!1,this._p2pTransport=null}}async _testP2P(){this._p2pTesting=!0,this._p2pTest=null;try{const t=await this._backend.testP2PRelay({derp:this._p2pDerp,secure:this._p2pSecure,ca_file:this._p2pCaFile});this._p2pTest={ok:t.ok,latency:t.latency_ms,error:t.error}}catch(t){this._p2pTest={ok:!1,error:String(t)}}this._p2pTesting=!1}async _testStun(){this._p2pStunTesting=!0,this._p2pStunTest=null;try{const t=await this._backend.testP2PStun({stun:this._p2pStun});this._p2pStunTest={ok:t.ok,mapped:t.mapped,latency:t.latency_ms,error:t.error}}catch(t){this._p2pStunTest={ok:!1,error:String(t)}}this._p2pStunTesting=!1}_renderProbeRow(t,s,n,o){return l`
      <div style="display:flex;align-items:center;justify-content:space-between;font-size:var(--font-sm);padding-top:8px;">
        <span style="display:flex;align-items:center;gap:6px;color:var(--text-muted);">
          <span style="width:8px;height:8px;border-radius:50%;background:${t?t.ok?"var(--green)":"var(--red)":"var(--text-muted)"};display:inline-block;"></span>
          ${t?t.ok?`${e("p2pTestOk")}${t.latency!=null?` · ${t.latency} ms`:""}${n}`:e("p2pTestFailed"):e("p2pUntested")}
        </span>
        <button class="save-btn" style="width:auto;padding:6px 16px;margin:0;"
          ?disabled=${s} @click=${o}>
          ${s?e("p2pTesting"):e("p2pTest")}
        </button>
      </div>
      ${t&&!t.ok?l`<p class="p2p-warning">${t.error??""}</p>`:u}
    `}async _copyP2PKey(){await k(this._p2pPublicKey),this._showSnackbar(e("copiedToClipboard"))}async _resetP2PKey(){const t=this._p2pPublicKey;this._resettingKey=!0;try{const s=await this._backend.resetP2PIdentity();this._p2pPublicKey=s.public_key,this._p2pRunning=s.running,this._p2pTransport=s.running?{direct:s.direct_peers,derp:s.derp_peers,attempts:s.punch_attempts,success:s.punch_success}:null,this._showP2PKey=!0,this._showResetKeyDialog=!1,this._showSnackbar(e("p2pKeyResetDone")),this._reconcileP2PIdentity()}catch(s){for(const n of[0,400,1200])if(n&&await new Promise(o=>setTimeout(o,n)),await this._fetchP2PIdentity(!0),t&&this._p2pPublicKey&&this._p2pPublicKey!==t){this._showResetKeyDialog=!1,this._showSnackbar(e("p2pKeyResetDone")),this._reconcileP2PIdentity();return}this._showSnackbar(`${e("p2pKeyResetFailed")}: ${s}`)}finally{this._resettingKey=!1}}_reconcileP2PIdentity(){this._fetchP2PIdentity(!0);for(const t of[1500,5e3])setTimeout(()=>{this._fetchP2PIdentity(!0)},t)}async _runDoctor(){this._doctorLoading=!0;try{this._doctor=await this._backend.getP2PDoctor()}catch(t){this._doctor=String(t)}this._doctorLoading=!1}async _copyDoctor(){await k(this._doctor),this._showSnackbar(e("copiedToClipboard"))}updated(t){if(t.has("_qrKey")&&this._qrKey){const s=this.renderRoot.querySelector("#qrCanvas");D(s,this._qrKey)}}disconnectedCallback(){super.disconnectedCallback();for(const t of this._unsubs)t();this._livenessTimer&&clearTimeout(this._livenessTimer)}_navigate(t){window.history.pushState({},"",t),window.dispatchEvent(new PopStateEvent("popstate"))}_showSnackbar(t){this._snackbar=t,setTimeout(()=>{this._snackbar="",this.requestUpdate()},2e3)}_applyP2PAdvanced(t){this._p2pMode=t?.transport==="quic"?"quic":"kcp",this._p2pQuicMtu=t?.quic?.mtu?String(t.quic.mtu):"",this._p2pQuicBatch=t?.quic?.relay_batch_bytes?String(t.quic.relay_batch_bytes):"",this._p2pQuicRelayFlush=t?.quic?.relay_flush||"",this._p2pQuicKeepAlive=t?.quic?.keep_alive||"",this._p2pQuicIdle=t?.quic?.idle||"",this._p2pQuicHandshake=t?.quic?.handshake_timeout||"",this._p2pSmuxInterval=t?.timeouts?.smux?.interval||"",this._p2pSmuxTimeout=t?.timeouts?.smux?.timeout||""}_quicPayload(){const t={};return this._p2pQuicMtu.trim()&&(t.mtu=Number(this._p2pQuicMtu)),this._p2pQuicBatch.trim()&&(t.relay_batch_bytes=Number(this._p2pQuicBatch)),this._p2pQuicRelayFlush.trim()&&(t.relay_flush=this._p2pQuicRelayFlush.trim()),this._p2pQuicKeepAlive.trim()&&(t.keep_alive=this._p2pQuicKeepAlive.trim()),this._p2pQuicIdle.trim()&&(t.idle=this._p2pQuicIdle.trim()),this._p2pQuicHandshake.trim()&&(t.handshake_timeout=this._p2pQuicHandshake.trim()),Object.keys(t).length?t:void 0}_smuxPayload(){const t={};return this._p2pSmuxInterval.trim()&&(t.interval=this._p2pSmuxInterval.trim()),this._p2pSmuxTimeout.trim()&&(t.timeout=this._p2pSmuxTimeout.trim()),Object.keys(t).length?t:void 0}_advancedError(){const t=v=>{if(!v.trim())return null;const _=Number(v);return Number.isInteger(_)?_:NaN},s=t(this._p2pQuicMtu);if(s!==null&&(Number.isNaN(s)||s<1200||s>1452))return e("settingsQUICMTUInvalid");const n=t(this._p2pQuicBatch);if(n!==null&&(Number.isNaN(n)||n<1||n>65536))return e("settingsQUICBatchInvalid");const o=v=>{if(!v.trim())return null;const _=U(v);return _===null?NaN:_},p=o(this._p2pQuicRelayFlush);if(p!==null&&(Number.isNaN(p)||p<0))return e("settingsDurationInvalid",{field:e("settingsQUICRelayFlush")});const c=o(this._p2pQuicKeepAlive);if(c!==null&&(Number.isNaN(c)||c<0))return e("settingsDurationInvalid",{field:e("settingsQUICKeepAlive")});const d=o(this._p2pQuicIdle);if(d!==null&&(Number.isNaN(d)||d<0))return e("settingsDurationInvalid",{field:e("settingsQUICIdle")});const f=o(this._p2pQuicHandshake);if(f!==null&&(Number.isNaN(f)||f<0))return e("settingsDurationInvalid",{field:e("settingsQUICHandshake")});if((d||45)<=(c||15))return e("settingsQUICIdleInvalid");const b=o(this._p2pSmuxInterval);if(b!==null&&(Number.isNaN(b)||b<0))return e("settingsDurationInvalid",{field:e("settingsSmuxInterval")});const m=o(this._p2pSmuxTimeout);return m!==null&&(Number.isNaN(m)||m<0)?e("settingsDurationInvalid",{field:e("settingsSmuxTimeout")}):(m||15)<2*(b||3)?e("settingsSmuxTimeoutInvalid"):null}async _saveSettings(){const t=this._advancedError();if(t){this._showSnackbar(t);return}const s=this._smuxPayload();this._saving=!0;try{await g({server:this._server,entrypoint:this._entrypoint,insecure:this._insecure,p2p:{derp:this._p2pDerp,secure:this._p2pSecure,ca_file:this._p2pCaFile,stun:this._p2pStun,direct:this._p2pDirect,ipv6:this._p2pIPv6,transport:this._p2pMode,quic:this._quicPayload(),timeouts:s?{smux:s}:void 0}}),this._showSnackbar("✓ "+e("saved"))}catch{this._showSnackbar(e("saveFailed"))}this._saving=!1}async _setTheme(t){this._theme=t,this.requestUpdate(),this._showSnackbar("✓ "+e(y.find(s=>s.value===t)?.labelKey??"settingsThemeSystem"));try{await g({theme:t})}catch{}}async _setLang(t){this._lang=t,this.requestUpdate(),this._showSnackbar("✓ "+e(x.find(s=>s.value===t)?.labelKey??"settingsLangEn"));try{await g({lang:t})}catch{}}async _setInterval(t){this._statsInterval=t,this.requestUpdate(),this._showSnackbar("✓ "+e($.find(s=>s.value===t)?.labelKey??"settingsInterval1s"));try{await g({stats_interval:t})}catch{}}_onInspectorUrlChange(t){this._inspectorUrl=t,this._livenessTimer&&clearTimeout(this._livenessTimer),this._livenessTimer=setTimeout(()=>this._checkLiveness(),500)}async _checkLiveness(){if(!this._inspectorUrl){this._inspectorConnected=!1,this._inspectorTested=!1;return}try{const t=await fetch(`${this._inspectorUrl.replace(/\/$/,"")}/liveness`);this._inspectorConnected=t.ok,this._inspectorTested=!0}catch{this._inspectorConnected=!1,this._inspectorTested=!0}this.requestUpdate()}async _saveInspectorUrl(){try{await g({inspector_url:this._inspectorUrl}),this._showSnackbar("✓ "+e("saved"))}catch{this._showSnackbar(e("saveFailed"))}}_cycleOption(t,s){const n=s.indexOf(t);return s[(n+1)%s.length]}render(){return l`
      <app-scaffold>
        <!-- AppBar -->
        <div slot="appBar" style="display:flex;align-items:center;gap:8px;">
          <button class="back-btn" @click=${()=>this._navigate("/")}>
            ${h("chevron-left")}
          </button>
          <span class="page-title">${e("settingsTitle")}</span>
        </div>

        <!-- App Info -->
        <div class="app-info">
          <div class="app-logo">
            <img src="/logo.png" alt="Wisper" />
          </div>
          <div class="app-name">${e("appName")}</div>
          <div class="app-tagline">${e("appSubtitle")}</div>
          <div class="app-version">${this._version?`v${this._version}`:""}</div>
          <div class="settings-links">
            <a href="https://wisper.gost.run/" target="_blank" rel="noopener" title="${e("linkHome")}">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>
              <span>${e("linkHome")}</span>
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
          <div class="section-title">${e("settingsServerConfig")}</div>
          <div class="card">
            <div class="card-padded">
              <div class="form-group">
                <label class="form-label">${e("settingsServer")}</label>
                <input class="form-input" .value=${this._server}
                  placeholder=${e("settingsServerHint")}
                  @input=${t=>{this._server=t.target.value}}>
              </div>
              <div class="form-group">
                <label class="form-label">${e("settingsEntrypoint")}</label>
                <input class="form-input" .value=${this._entrypoint}
                  placeholder=${e("settingsEntrypointHint")}
                  @input=${t=>{this._entrypoint=t.target.value}}>
              </div>
              <div class="switch-row" style="border-bottom:none;">
                <div>
                  <div class="switch-label">${e("settingsInsecure")}</div>
                  <div class="switch-desc">${e("settingsInsecureDesc")}</div>
                </div>
                <div class="switch ${this._insecure?"on":""}"
                  @click=${()=>{this._insecure=!this._insecure}}>
                  <div class="switch-knob"></div>
                </div>
              </div>
              <button class="save-btn" ?disabled=${this._saving} @click=${this._saveSettings}>
                ${h("check")} ${e("btnSave")}
              </button>
            </div>
          </div>
        </div>

        <!-- P2P -->
        <div class="section">
          <div class="section-title">${e("settingsP2P")}</div>
          <div class="card">
            <div class="card-padded">
              <div class="form-group">
                <label class="form-label">${e("p2pIdentity")}</label>
                <div style="display:flex;align-items:center;gap:8px;">
                  <span class="identity-key ${this._showP2PKey?"":"masked"}">${this._showP2PKey?this._p2pPublicKey:Q(this._p2pPublicKey)}</span>
                  <button class="copy-btn-mini" title="${e("qrCode")}" @click=${()=>{this._qrKey=this._p2pPublicKey}}>
                    ${h("qr")}
                  </button>
                  <button class="copy-btn-mini" title="${e("btnCopy")}" @click=${()=>this._copyP2PKey()}>
                    ${h("copy")}
                  </button>
                  <button class="copy-btn-mini" title="${this._showP2PKey?e("hideKey"):e("revealKey")}"
                    @click=${()=>{this._showP2PKey=!this._showP2PKey}}>
                    ${h(this._showP2PKey?"eye-off":"eye")}
                  </button>
                </div>
                <p class="hint">${e("p2pIdentityHint")}</p>
                ${this._p2pRunning?"":l`<p class="hint">${e("p2pIdentityIdle")}</p>`}
                ${this._p2pTransport?l`<p class="hint">
                      ${e("p2pTransport")}: ${e("p2pTransportDirect")} ${this._p2pTransport.direct} ·
                      ${e("p2pTransportRelay")} ${this._p2pTransport.derp}
                      ${this._p2pTransport.attempts>0?l`· ${e("p2pTransportPunch")} ${this._p2pTransport.success}/${this._p2pTransport.attempts}`:u}
                    </p>`:u}
                <button class="reset-key-btn" @click=${()=>{this._showResetKeyDialog=!0}}>
                  ${e("p2pKeyReset")}
                </button>
              </div>

              <div class="p2p-divider"></div>

              <div class="form-group">
                <label class="form-label">${e("settingsP2PDerp")}</label>
                <input class="form-input" .value=${this._p2pDerp}
                  placeholder="wss://derp.gost.run/derp"
                  @input=${t=>{this._p2pDerp=t.target.value,this._p2pTest=null}}>
              </div>
              ${this._renderProbeRow(this._p2pTest,this._p2pTesting,"",()=>this._testP2P())}

              <div class="p2p-divider"></div>

              <div class="switch-row p2p-switch">
                <div>
                  <div class="switch-label">${e("settingsP2PSecure")}</div>
                  <div class="switch-desc">${e("settingsP2PSecureDesc")}</div>
                </div>
                <div class="switch ${this._p2pSecure?"on":""}"
                  @click=${()=>{this._p2pSecure=!this._p2pSecure,this._p2pTest=null}}>
                  <div class="switch-knob"></div>
                </div>
              </div>
              <div class="form-group">
                <label class="form-label">${e("settingsP2PCAFile")}</label>
                <input class="form-input" .value=${this._p2pCaFile}
                  placeholder="/path/to/ca.pem"
                  @input=${t=>{this._p2pCaFile=t.target.value,this._p2pTest=null}}>
                <p class="hint">${e("settingsP2PCAFileHint")}</p>
              </div>

              <div class="p2p-divider"></div>

              <div class="switch-row p2p-switch">
                <div>
                  <div class="switch-label">${e("settingsP2PDirect")}</div>
                  <div class="switch-desc">${e("settingsP2PDirectDesc")}</div>
                </div>
                <div class="switch ${this._p2pDirect?"on":""}"
                  @click=${()=>{this._p2pDirect=!this._p2pDirect}}>
                  <div class="switch-knob"></div>
                </div>
              </div>
              <div class="switch-row p2p-switch">
                <div>
                  <div class="switch-label">${e("settingsP2PIPv6")}</div>
                  <div class="switch-desc">${e("settingsP2PIPv6Desc")}</div>
                </div>
                <div class="switch ${this._p2pIPv6?"on":""}"
                  @click=${()=>{this._p2pIPv6=!this._p2pIPv6}}>
                  <div class="switch-knob"></div>
                </div>
              </div>
              <div class="form-group">
                <label class="form-label">${e("settingsP2PStun")}</label>
                <input class="form-input" .value=${this._p2pStun}
                  list="p2p-stun-presets"
                  placeholder="derp.gost.run:3478"
                  @input=${t=>{this._p2pStun=t.target.value,this._p2pStunTest=null}}>
                <datalist id="p2p-stun-presets">
                  <option value="stun.cloudflare.com:3478"></option>
                  <option value="stun.l.google.com:19302"></option>
                </datalist>
                <p class="hint">${e("settingsP2PStunHint")}</p>
                ${this._renderProbeRow(this._p2pStunTest,this._p2pStunTesting,this._p2pStunTest?.mapped?` · ${e("p2pStunMapped")} ${this._p2pStunTest.mapped}`:"",()=>this._testStun())}
              </div>

              <div class="p2p-divider"></div>

              <div class="form-group">
                <label class="form-label">${e("settingsP2PTransport")}</label>
                <select class="form-input" .value=${this._p2pMode}
                  @change=${t=>{this._p2pMode=t.target.value==="quic"?"quic":"kcp"}}>
                  <option value="kcp">${e("settingsTransportKCP")}</option>
                  <option value="quic">${e("settingsTransportQUIC")}</option>
                </select>
                <p class="hint">${this._p2pMode==="quic"?e("settingsTransportQUICHint"):e("settingsTransportKCPHint")}</p>
              </div>

              <button class="advanced-btn" @click=${()=>{this._p2pAdvanced=!this._p2pAdvanced}}>
                <span>${e("settingsAdvanced")}</span>
                ${h(this._p2pAdvanced?"chevron-up":"chevron-down")}
              </button>
              ${this._p2pAdvanced?l`<div class="advanced-fields">
                    ${this._p2pMode==="kcp"?l`
                          <p class="hint">${e("settingsSmuxHint")}</p>
                          <div class="form-group">
                            <label class="form-label">${e("settingsSmuxInterval")}</label>
                            <input class="form-input" .value=${this._p2pSmuxInterval}
                              placeholder="3s"
                              @input=${t=>{this._p2pSmuxInterval=t.target.value}}>
                          </div>
                          <div class="form-group">
                            <label class="form-label">${e("settingsSmuxTimeout")}</label>
                            <input class="form-input" .value=${this._p2pSmuxTimeout}
                              placeholder="15s"
                              @input=${t=>{this._p2pSmuxTimeout=t.target.value}}>
                          </div>
                        `:l`
                          <p class="hint">${e("settingsQUICHint")}</p>
                          <div class="form-group">
                            <label class="form-label">${e("settingsQUICMTU")}</label>
                            <input class="form-input" type="number" min="1200" max="1452"
                              .value=${this._p2pQuicMtu} placeholder="1200"
                              @input=${t=>{this._p2pQuicMtu=t.target.value}}>
                          </div>
                          <div class="form-group">
                            <label class="form-label">${e("settingsQUICBatch")}</label>
                            <input class="form-input" type="number" min="1" max="65536"
                              .value=${this._p2pQuicBatch} placeholder="32768"
                              @input=${t=>{this._p2pQuicBatch=t.target.value}}>
                          </div>
                          <div class="form-group">
                            <label class="form-label">${e("settingsQUICRelayFlush")}</label>
                            <input class="form-input" .value=${this._p2pQuicRelayFlush}
                              placeholder="200µs"
                              @input=${t=>{this._p2pQuicRelayFlush=t.target.value}}>
                          </div>
                          <div class="form-group">
                            <label class="form-label">${e("settingsQUICKeepAlive")}</label>
                            <input class="form-input" .value=${this._p2pQuicKeepAlive}
                              placeholder="5s"
                              @input=${t=>{this._p2pQuicKeepAlive=t.target.value}}>
                          </div>
                          <div class="form-group">
                            <label class="form-label">${e("settingsQUICIdle")}</label>
                            <input class="form-input" .value=${this._p2pQuicIdle}
                              placeholder="15s"
                              @input=${t=>{this._p2pQuicIdle=t.target.value}}>
                          </div>
                          <div class="form-group">
                            <label class="form-label">${e("settingsQUICHandshake")}</label>
                            <input class="form-input" .value=${this._p2pQuicHandshake}
                              placeholder="10s"
                              @input=${t=>{this._p2pQuicHandshake=t.target.value}}>
                          </div>
                        `}
                  </div>`:u}

              <button class="save-btn" ?disabled=${this._saving} @click=${this._saveSettings}>
                ${h("check")} ${e("btnSave")}
              </button>
            </div>
          </div>
        </div>

        <!-- Diagnostics -->
        <div class="section">
          <div class="section-title">${e("doctorTitle")}</div>
          <div class="card">
            <div class="card-padded">
              <p class="hint" style="margin-top:0;">${e("doctorDesc")}</p>
              <div style="display:flex;align-items:center;gap:8px;margin-top:8px;">
                <button class="save-btn" style="width:auto;padding:6px 16px;margin:0;"
                  ?disabled=${this._doctorLoading} @click=${this._runDoctor}>
                  ${this._doctorLoading?e("doctorRunning"):e("doctorRun")}
                </button>
                ${this._doctor?l`<button class="copy-btn-mini" style="border:1px solid var(--border);padding:6px;"
                      title="${e("btnCopy")}" @click=${this._copyDoctor}>
                      ${h("copy")}
                    </button>`:u}
              </div>
              ${this._doctor?l`<pre class="doctor-output">${this._doctor}</pre>`:u}
            </div>
            <!-- The host's own event history sits with the diagnostics: both
                 answer "what happened", and neither is a setting. -->
            <div class="selector-row" @click=${()=>this._navigate("/settings/events")}>
              <span class="selector-label">${e("eventsGlobalTitle")}</span>
              <span class="selector-value">${h("chevron-right")}</span>
            </div>
          </div>
        </div>

        <!-- Inspector -->
        <div class="section">
          <div class="section-title">🔍 Inspector</div>
          <div class="card">
            <div class="card-padded">
              <p style="font-size:var(--font-sm);color:var(--text-muted);margin-bottom:12px;">
                ${e("inspectorSettingsDesc")}
              </p>
              <div class="form-group">
                <label class="form-label">${e("inspectorSettingsLabel")}</label>
                <input class="form-input" .value=${this._inspectorUrl}
                  placeholder=${e("inspectorUrlPlaceholder")}
                  @input=${t=>this._onInspectorUrlChange(t.target.value)}
                  @blur=${()=>this._saveInspectorUrl()}>
                <p class="hint">${e("inspectorSettingsHint")}</p>
              </div>
              <div style="display:flex;align-items:center;justify-content:space-between;font-size:var(--font-sm);padding-top:8px;">
                <span style="display:flex;align-items:center;gap:6px;color:var(--text-muted);">
                  <span style="width:8px;height:8px;border-radius:50%;background:${this._inspectorTested?this._inspectorConnected?"var(--green)":"var(--red)":"var(--text-muted)"};display:inline-block;"></span>
                  ${this._inspectorTested?this._inspectorConnected?e("inspectorConnected"):e("inspectorUnreachable"):e("inspectorUntested")}
                </span>
                <button class="save-btn" style="width:auto;padding:6px 16px;margin:0;"
                  @click=${()=>this._checkLiveness()}>
                  ${e("inspectorTest")}
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Preferences -->
        <div class="section">
          <div class="section-title">${e("settingsPreferences")}</div>
          <div class="card">
            <div class="selector-row" @click=${()=>this._setLang(this._cycleOption(this._lang,x.map(t=>t.value)))}>
              <span class="selector-label">${e("settingsLanguage")}</span>
              <span class="selector-value">
                ${e(x.find(t=>t.value===this._lang)?.labelKey??"settingsLangEn")}
                ${h("chevron-right")}
              </span>
            </div>
            <div class="selector-row" @click=${()=>this._setTheme(this._cycleOption(this._theme,y.map(t=>t.value)))}>
              <span class="selector-label">${e("settingsTheme")}</span>
              <span class="selector-value">
                ${e(y.find(t=>t.value===this._theme)?.labelKey??"settingsThemeSystem")}
                ${h("chevron-right")}
              </span>
            </div>
            <div class="selector-row" @click=${()=>this._setInterval(this._cycleOption(this._statsInterval,$.map(t=>t.value)))}>
              <span class="selector-label">${e("settingsStatsInterval")}</span>
              <span class="selector-value">
                ${e($.find(t=>t.value===this._statsInterval)?.labelKey??"settingsInterval1s")}
                ${h("chevron-right")}
              </span>
            </div>
          </div>
        </div>

        ${this._qrKey?l`
            <div class="dialog-overlay" @click=${()=>{this._qrKey=""}}>
              <div class="dialog-box" @click=${t=>t.stopPropagation()}>
                <div class="dialog-title">${e("qrCode")}</div>
                <div class="qr-body">
                  <canvas id="qrCanvas"></canvas>
                  <div class="qr-text">${this._qrKey}</div>
                </div>
                <div class="dialog-actions">
                  <button class="dialog-btn cancel" @click=${()=>{this._qrKey=""}}>
                    ${e("btnClose")}
                  </button>
                </div>
              </div>
            </div>
          `:u}

        ${this._showResetKeyDialog?l`
            <div class="dialog-overlay"
              @click=${()=>{this._resettingKey||(this._showResetKeyDialog=!1)}}>
              <div class="dialog-box" @click=${t=>t.stopPropagation()}>
                <div class="dialog-title">${e("p2pKeyResetTitle")}</div>
                <div class="dialog-message">${e("p2pKeyResetWarning")}</div>
                <div class="dialog-actions">
                  <button class="dialog-btn cancel" ?disabled=${this._resettingKey}
                    @click=${()=>{this._showResetKeyDialog=!1}}>
                    ${e("btnCancel")}
                  </button>
                  <button class="dialog-btn danger" ?disabled=${this._resettingKey}
                    @click=${()=>this._resetP2PKey()}>
                    ${this._resettingKey?e("p2pKeyResetting"):e("btnReset")}
                  </button>
                </div>
              </div>
            </div>
          `:u}

        ${this._snackbar?l`<div class="toast">${this._snackbar}</div>`:""}
      </app-scaffold>
    `}};i.styles=K`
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
  `;a([r()],i.prototype,"_server",2);a([r()],i.prototype,"_entrypoint",2);a([r()],i.prototype,"_insecure",2);a([r()],i.prototype,"_p2pDerp",2);a([r()],i.prototype,"_p2pSecure",2);a([r()],i.prototype,"_p2pCaFile",2);a([r()],i.prototype,"_p2pStun",2);a([r()],i.prototype,"_p2pDirect",2);a([r()],i.prototype,"_p2pIPv6",2);a([r()],i.prototype,"_p2pMode",2);a([r()],i.prototype,"_p2pAdvanced",2);a([r()],i.prototype,"_p2pQuicMtu",2);a([r()],i.prototype,"_p2pQuicBatch",2);a([r()],i.prototype,"_p2pQuicRelayFlush",2);a([r()],i.prototype,"_p2pQuicKeepAlive",2);a([r()],i.prototype,"_p2pQuicIdle",2);a([r()],i.prototype,"_p2pQuicHandshake",2);a([r()],i.prototype,"_p2pSmuxInterval",2);a([r()],i.prototype,"_p2pSmuxTimeout",2);a([r()],i.prototype,"_showP2PKey",2);a([r()],i.prototype,"_qrKey",2);a([r()],i.prototype,"_p2pTesting",2);a([r()],i.prototype,"_p2pTest",2);a([r()],i.prototype,"_p2pStunTesting",2);a([r()],i.prototype,"_p2pStunTest",2);a([r()],i.prototype,"_p2pPublicKey",2);a([r()],i.prototype,"_p2pRunning",2);a([r()],i.prototype,"_p2pTransport",2);a([r()],i.prototype,"_showResetKeyDialog",2);a([r()],i.prototype,"_resettingKey",2);a([r()],i.prototype,"_doctor",2);a([r()],i.prototype,"_doctorLoading",2);a([r()],i.prototype,"_theme",2);a([r()],i.prototype,"_lang",2);a([r()],i.prototype,"_statsInterval",2);a([r()],i.prototype,"_inspectorUrl",2);a([r()],i.prototype,"_inspectorConnected",2);a([r()],i.prototype,"_inspectorTested",2);a([r()],i.prototype,"_snackbar",2);a([r()],i.prototype,"_saving",2);a([r()],i.prototype,"_version",2);i=a([C("settings-page")],i);export{i as SettingsPage};
