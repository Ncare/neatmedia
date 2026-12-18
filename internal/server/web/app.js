const state = {
  info: { mode: 'server', os: 'linux', nativeDialog: false },
  config: {},
  activeTab: 'movies', // movies | tv | history | settings
  filter: 'all',
  movies: [],
  tvShows: [],
  history: [],
  selectedMovieId: null,
  selectedTVId: null,
  checkedMovies: new Set(),
  checkedTV: new Set(),
  busy: false,
  modalItemId: null,
  matchSource: 'tmdb', // tmdb | douban
  artworkTab: 'poster',
  dirModalCallback: null,
  dirModalCurrent: '',
  dirModalParent: '',
};

async function api(url, opts = {}) {
  const res = await fetch(url, {
    headers: { 'Content-Type': 'application/json', ...(opts.headers || {}) },
    ...opts,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `请求失败 (${res.status})`);
  }
  return data;
}

function imgUrl(path, size = 'w500') {
  if (!path) return '';
  if (path.startsWith('http://') || path.startsWith('https://')) return path;
  return `/api/tmdb/image?path=${encodeURIComponent(path)}&size=${encodeURIComponent(size)}`;
}

function localImgUrl(filePath) {
  if (!filePath) return '';
  return `/api/local/image?path=${encodeURIComponent(filePath)}`;
}

function itemPosterSrc(item, size = 'w342') {
  if (item.meta?.posterPath) return imgUrl(item.meta.posterPath, size);
  if (item.companions?.poster) return localImgUrl(item.companions.poster);
  return '';
}

function itemBackdropSrc(item, size = 'w1280') {
  if (item.meta?.backdropPath) return imgUrl(item.meta.backdropPath, size);
  if (item.companions?.fanart) return localImgUrl(item.companions.fanart);
  return '';
}

function episodeThumbSrc(ep, item) {
  if (ep.meta?.stillPath) return imgUrl(ep.meta.stillPath, 'w300');
  if (ep.thumbPath) return localImgUrl(ep.thumbPath);
  if (item) return itemBackdropSrc(item, 'w500');
  return '';
}

function formatBytes(bytes) {
  if (!bytes || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  return `${val.toFixed(idx >= 2 ? 1 : 0)} ${units[idx]}`;
}

function escapeHtml(s) {
  return String(s ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;');
}

let toastTimer = null;
function showToast(msg) {
  const el = document.getElementById('toast');
  el.textContent = msg;
  el.classList.remove('hidden');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.add('hidden'), 3200);
}

function setTheme(theme, persist = false) {
  if (!['cinema', 'light', 'slate'].includes(theme)) theme = 'cinema';
  document.body.setAttribute('data-theme', theme);
  ['cinema', 'light', 'slate'].forEach(t => {
    document.getElementById('th-' + t).classList.toggle('active', t === theme);
  });
  state.config.theme = theme;
  if (persist) {
    api('/api/config', { method: 'PUT', body: JSON.stringify(state.config) }).catch(() => {});
  }
}

function currentItems() {
  return state.activeTab === 'tv' ? state.tvShows : state.movies;
}

function currentCheckedSet() {
  return state.activeTab === 'tv' ? state.checkedTV : state.checkedMovies;
}

function currentSelectedId() {
  return state.activeTab === 'tv' ? state.selectedTVId : state.selectedMovieId;
}

function setCurrentSelectedId(id) {
  if (state.activeTab === 'tv') state.selectedTVId = id;
  else state.selectedMovieId = id;
}

function statusMeta(item) {
  if (item.status === 'moved') return { text: '已入库', cls: 'badge-ok' };
  if (item.status === 'renamed') return { text: '已重命名', cls: 'badge-accent' };
  if (item.status === 'skipped') return { text: '冲突跳过', cls: 'badge-warn' };
  if (item.conflict && state.config.conflictPolicy === 'skip') return { text: '目标冲突', cls: 'badge-warn' };
  if (item.status === 'scraped' && item.fromLocalNfo) return { text: '本地 NFO', cls: 'badge-accent' };
  if (item.status === 'scraped') return { text: '已刮削', cls: 'badge-ok' };
  if (item.status === 'unmatched') return { text: '未识别', cls: 'badge-err' };
  return { text: '待刮削', cls: 'badge-neutral' };
}

function updateSidebar() {
  document.getElementById('badge-movies').textContent = state.movies.length;
  document.getElementById('badge-tv').textContent = state.tvShows.length;
  document.getElementById('badge-history').textContent = state.history.length;

  const dot = document.getElementById('tmdb-dot');
  const txt = document.getElementById('tmdb-status-text');
  const proxySum = document.getElementById('proxy-summary');

  if (state.config.tmdbApiKey) {
    dot.className = 'status-dot ok';
    txt.textContent = 'TMDB Key 已配置';
  } else {
    dot.className = 'status-dot warn';
    txt.textContent = '未配置 API Key';
  }

  if (state.config.proxyType && state.config.proxyType !== 'none' && state.config.proxyUrl) {
    proxySum.textContent = `${state.config.proxyType.toUpperCase()} · ${state.config.proxyUrl}`;
  } else {
    proxySum.textContent = '直连模式';
  }
}

function switchTab(tab) {
  state.activeTab = tab;
  state.filter = 'all';

  const isWb = tab === 'movies' || tab === 'tv';
  document.getElementById('view-workbench').classList.toggle('hidden', !isWb);
  document.getElementById('view-history').classList.toggle('hidden', tab !== 'history');
  document.getElementById('view-settings').classList.toggle('hidden', tab !== 'settings');

  ['movies', 'tv', 'history', 'settings'].forEach(t => {
    document.getElementById('nav-' + t).classList.toggle('active', t === tab);
  });

  if (isWb) {
    const isTV = tab === 'tv';
    document.getElementById('wb-dir-label').textContent = isTV ? '剧集源' : '电影源';
    document.getElementById('wb-source-path').textContent = (isTV ? state.config.tvSourceDir : state.config.movieSourceDir) || '未选择源目录';
    document.getElementById('wb-target-path').textContent = (isTV ? state.config.tvTargetDir : state.config.movieTargetDir) || '未选择目标目录';
    document.getElementById('search-input').value = '';
    renderFilterPills();
    renderList();
    renderDetail();
  } else if (tab === 'history') {
    loadHistory();
  } else if (tab === 'settings') {
    syncSettingsForm();
  }
}

function renderFilterPills() {
  const items = currentItems();
  const counts = {
    all: items.length,
    pending: items.filter(i => i.status === 'pending' || i.status === 'unmatched').length,
    scraped: items.filter(i => i.status === 'scraped').length,
    renamed: items.filter(i => i.status === 'renamed').length,
  };
  const defs = [
    ['all', `全部 ${counts.all}`],
    ['pending', `待刮削 ${counts.pending}`],
    ['scraped', `已刮削 ${counts.scraped}`],
    ['renamed', `已重命名 ${counts.renamed}`],
  ];
  document.getElementById('filter-pills').innerHTML = defs.map(([k, label]) => `
    <button class="filter-pill ${state.filter === k ? 'active' : ''}" onclick="setFilter('${k}')">${label}</button>
  `).join('');
}

function setFilter(f) {
  state.filter = f;
  renderFilterPills();
  renderList();
}

function filteredItems() {
  const q = (document.getElementById('search-input')?.value || '').trim().toLowerCase();
  return currentItems().filter(item => {
    if (state.filter === 'pending' && item.status !== 'pending' && item.status !== 'unmatched') return false;
    if (state.filter === 'scraped' && item.status !== 'scraped') return false;
    if (state.filter === 'renamed' && item.status !== 'renamed') return false;
    if (!q) return true;
    const hay = `${item.fileName || item.dirName || ''} ${item.parsedTitle || ''} ${item.meta?.title || ''} ${item.meta?.originalTitle || ''}`.toLowerCase();
    return hay.includes(q);
  });
}

function renderList() {
  const list = filteredItems();
  const checked = currentCheckedSet();
  const selId = currentSelectedId();
  const isTV = state.activeTab === 'tv';

  document.getElementById('list-count').textContent = `${list.length} 项`;
  const selItem = currentItems().find(i => i.id === selId);
  const scopeLabel = checked.size > 0
    ? `批量已选 ${checked.size} 项`
    : (selItem ? '单条模式（操作当前选中项）' : '未选择项目');
  document.getElementById('selected-count').textContent = scopeLabel;
  document.getElementById('select-all-cb').checked = list.length > 0 && list.every(i => checked.has(i.id));

  const suffix = checked.size > 0 ? ` (${checked.size})` : '';
  const btnScrape = document.getElementById('btn-step-scrape');
  const btnRename = document.getElementById('btn-step-rename');
  const btnMove = document.getElementById('btn-step-move');
  btnScrape.innerHTML = `<span class="step-num">1</span> 匹配刮削${suffix}`;
  btnRename.innerHTML = `<span class="step-num">2</span> 重命名${suffix}`;
  btnMove.innerHTML = `<span class="step-num">3</span> 移动入库${suffix}`;

  // Highlight the next recommended step based on currently selected item's status.
  let activeStep = 'scrape';
  if (selItem) {
    if (selItem.status === 'renamed') activeStep = 'move';
    else if (selItem.status === 'scraped') activeStep = 'rename';
    else activeStep = 'scrape';
  }
  btnScrape.classList.toggle('step-active', activeStep === 'scrape');
  btnRename.classList.toggle('step-active', activeStep === 'rename');
  btnMove.classList.toggle('step-active', activeStep === 'move');

  const container = document.getElementById('items-list');
  if (list.length === 0) {
    container.innerHTML = `
      <div class="empty-state">
        <div style="font-size:13px; color:var(--text-sub)">暂无扫描到的${isTV ? '剧集' : '电影'}</div>
        <div style="font-size:12px">请选择${isTV ? '剧集' : '电影'}源目录并点击「扫描目录」</div>
      </div>
    `;
    return;
  }

  container.innerHTML = list.map(item => {
    const st = statusMeta(item);
    const title = item.meta?.title || item.parsedTitle || item.fileName || item.dirName;
    const year = item.meta?.year || item.parsedYear || '';
    const subName = isTV ? item.dirName : item.fileName;
    const sizeText = isTV
      ? `${item.episodes?.length || 0} 集 · ${formatBytes(item.totalSize)}`
      : formatBytes(item.size);
    const posterSrc = itemPosterSrc(item, 'w185');
    const poster = posterSrc
      ? `<img src="${posterSrc}" alt="" loading="lazy" />`
      : escapeHtml((title || '?').slice(0, 2));

    const ratingHtml = item.meta?.rating > 0
      ? `<span class="row-rating">★ ${Number(item.meta.rating).toFixed(1)}</span>`
      : `<span style="color:var(--text-muted)">暂无评分</span>`;

    return `
      <div class="media-row ${item.id === selId ? 'selected' : ''}" onclick="selectItem('${item.id}')">
        <input type="checkbox" ${checked.has(item.id) ? 'checked' : ''} onclick="event.stopPropagation(); toggleItemCheck('${item.id}', this.checked)" />
        <div class="poster-thumb">${poster}</div>
        <div class="row-info">
          <div class="row-top">
            <div class="row-title">${escapeHtml(title)}${year ? ` <span style="font-weight:400; color:var(--text-muted)">(${year})</span>` : ''}</div>
            <span class="badge ${st.cls}">${st.text}</span>
          </div>
          <div class="row-sub mono" title="${escapeHtml(subName)}">${escapeHtml(subName)}</div>
          <div class="row-meta">
            ${ratingHtml}
            <span class="row-size mono">${escapeHtml(sizeText)}</span>
          </div>
        </div>
      </div>
    `;
  }).join('');
}

function selectItem(id) {
  setCurrentSelectedId(id);
  renderList();
  renderDetail();
}

function toggleItemCheck(id, val) {
  const set = currentCheckedSet();
  if (val) set.add(id);
  else set.delete(id);
  renderList();
}

function toggleSelectAll(val) {
  const set = currentCheckedSet();
  filteredItems().forEach(i => {
    if (val) set.add(i.id);
    else set.delete(i.id);
  });
  renderList();
}

function renderDetail() {
  const pane = document.getElementById('detail-col');
  const isTV = state.activeTab === 'tv';
  const item = currentItems().find(i => i.id === currentSelectedId());

  if (!item) {
    pane.innerHTML = `
      <div class="empty-state">
        <div style="font-size:15px; font-weight:600; color:var(--text-main)">NeatMedia ${isTV ? '剧集' : '电影'}整理工作台</div>
        <div style="font-size:12.5px; max-width:420px">选择源目录并点击「扫描目录」，即可按 <b>1. 匹配刮削 → 2. 重命名 → 3. 移动入库</b> 三步完成媒体库整理。</div>
      </div>
    `;
    return;
  }

  const st = statusMeta(item);
  const meta = item.meta;

  if (!meta) {
    pane.innerHTML = `
      <div class="detail-body" style="padding-top:36px; max-width:640px; margin:0 auto">
        <div class="card" style="text-align:center; display:flex; flex-direction:column; gap:12px; align-items:center">
          <span class="badge ${st.cls}">${st.text}</span>
          <h2 style="font-size:17px">${escapeHtml(item.parsedTitle || item.fileName || item.dirName)}</h2>
          <div class="mono" style="font-size:12px; color:var(--text-muted); word-break:break-all">${escapeHtml(item.filePath || item.showDir)}</div>
          ${item.error ? `<div style="font-size:12px; color:var(--err)">${escapeHtml(item.error)}</div>` : ''}
          <div style="display:flex; gap:10px; margin-top:6px; flex-wrap:wrap; justify-content:center">
            <button class="btn btn-primary" onclick="scrapeSingle('${item.id}')">自动匹配并刮削</button>
            <button class="btn" onclick="openMatchModal('${item.id}')">手动搜索 TMDB</button>
            <button class="btn" onclick="openEditModal('${item.id}')">手动填写元数据</button>
          </div>
        </div>
      </div>
    `;
    return;
  }

  const backdropSrc = itemBackdropSrc(item, 'w1280');
  const backdropStyle = backdropSrc
    ? `background-image: url('${backdropSrc}')`
    : '';
  const posterSrc = itemPosterSrc(item, 'w342');
  const posterHtml = posterSrc
    ? `<img src="${posterSrc}" alt="" />`
    : escapeHtml((meta.title || '?').slice(0, 2));

  const infoItems = isTV
    ? [
        { k: '首播日期', v: meta.firstAirDate || '-' },
        { k: '状态 / 季数', v: `${meta.status || '-'} · 共 ${meta.numberOfSeasons || 0} 季` },
        { k: '导演', v: (meta.creators || []).join(' / ') || '-' },
        { k: '播出平台 / 地区', v: [...(meta.networks || []), ...(meta.countries || [])].slice(0, 2).join(' · ') || '-' },
        { k: 'IMDb ID', v: meta.imdbId || '-' },
      ]
    : [
        { k: '上映日期', v: meta.releaseDate || '-' },
        { k: '片长', v: meta.runtime ? `${meta.runtime} 分钟` : '-' },
        { k: '导演', v: (meta.directors || []).join(' / ') || '-' },
        { k: '地区 / 分级', v: [((meta.countries || [])[0] || ''), meta.certification || ''].filter(Boolean).join(' · ') || '-' },
        { k: 'IMDb ID', v: meta.imdbId || '-' },
      ];

  const castHtml = (meta.cast && meta.cast.length > 0) ? `
    <div>
      <div class="section-head">
        <span class="section-title">主要演员</span>
        <span style="font-size:11px; color:var(--text-muted)">同步写入 NFO 演职员信息</span>
      </div>
      <div class="cast-row">
        ${meta.cast.map(a => `
          <div class="cast-card">
            <div class="cast-avatar">
              ${a.profilePath ? `<img src="${imgUrl(a.profilePath, 'w185')}" alt="" loading="lazy" onerror="this.replaceWith(document.createTextNode('${escapeJs((a.name || '?').slice(0, 1))}'))" />` : escapeHtml((a.name || '?').slice(0, 1))}
            </div>
            <div class="cast-name" title="${escapeHtml(a.name)}">${escapeHtml(a.name)}</div>
            <div class="cast-role" title="${escapeHtml(a.role)}">${escapeHtml(a.role || '')}</div>
          </div>
        `).join('')}
      </div>
    </div>
  ` : '';

  const movieStillsHtml = (() => {
    if (isTV) return '';
    const backdrops = meta.backdrops || [];
    const localFanart = item.companions?.fanart ? localImgUrl(item.companions.fanart) : '';
    if (backdrops.length === 0 && !localFanart && !meta.backdropPath) {
      return '';
    }
    const cards = backdrops.length > 0
      ? backdrops.slice(0, 8).map(b => {
          const isCur = b.filePath === meta.backdropPath;
          return `
            <div class="still-card ${isCur ? 'active' : ''}" onclick="setMovieBackdrop('${item.id}', '${escapeJs(b.filePath)}')" title="点击设为电影背景图 fanart.jpg">
              <img src="${imgUrl(b.filePath, 'w500')}" alt="" loading="lazy" />
              ${isCur ? '<span class="still-badge">当前 fanart</span>' : ''}
            </div>
          `;
        }).join('')
      : `
          <div class="still-card active" onclick="loadMovieStills('${item.id}')" title="点击加载更多 TMDB 剧照">
            <img src="${meta.backdropPath ? imgUrl(meta.backdropPath, 'w500') : localFanart}" alt="" loading="lazy" />
            <span class="still-badge">当前 fanart</span>
          </div>
        `;

    return `
      <div>
        <div class="section-head">
          <span class="section-title">电影剧照 (fanart)</span>
          ${backdrops.length === 0
            ? `<button class="btn btn-sm" onclick="loadMovieStills('${item.id}')">从 TMDB 加载更多剧照</button>`
            : `<span style="font-size:11px; color:var(--text-muted)">点击任意剧照可设为 fanart.jpg</span>`
          }
        </div>
        <div class="stills-row">${cards}</div>
      </div>
    `;
  })();

  const pathSection = isTV ? `
    <div>
      <div class="section-head">
        <span class="section-title">分集与单集剧照预览 (${item.episodes.length} 集)</span>
        <span class="mono" style="font-size:11px; color:var(--text-muted)">tvshow.nfo · 季海报 · 单集 .nfo + -thumb.jpg</span>
      </div>
      <div style="display:flex; flex-direction:column; gap:8px">
        ${item.episodes.map(ep => {
          const code = `S${String(ep.season).padStart(2, '0')}E${String(ep.episode).padStart(2, '0')}`;
          const epTitle = ep.meta?.name || '未获取到单集标题';
          const thumbSrc = episodeThumbSrc(ep, item);
          const thumbHtml = thumbSrc
            ? `<img src="${thumbSrc}" alt="" loading="lazy" />`
            : '';
          const epSpecs = ep.mediaInfo
            ? [ep.mediaInfo.resolution, ep.mediaInfo.videoCodec, ep.mediaInfo.audioCodec, ep.mediaInfo.hdr].filter(Boolean)
            : [];
          const epSpecsHtml = epSpecs.length > 0
            ? `<div style="display:flex; gap:5px; flex-wrap:wrap; margin-top:4px">${epSpecs.map(t => `<span class="tag mono" style="font-size:10px; padding:1px 6px; color:var(--accent-text)">${escapeHtml(t)}</span>`).join('')}</div>`
            : '';
          return `
            <div class="ep-card">
              <div class="ep-thumb">
                ${thumbHtml}
                <span class="ep-code-badge">${code}</span>
              </div>
              <div style="flex:1; min-width:0; font-size:12px">
                <div style="display:flex; justify-content:space-between; gap:8px">
                  <span style="font-weight:600">${code} · ${escapeHtml(epTitle)}</span>
                  <span class="mono" style="font-size:11px; color:var(--text-muted)">${escapeHtml(ep.meta?.airDate || '')}</span>
                </div>
                <div class="mono" style="font-size:11px; color:var(--text-muted); margin-top:3px; overflow:hidden; text-overflow:ellipsis; white-space:nowrap">${escapeHtml(ep.fileName)}</div>
                ${epSpecsHtml}
                <div class="mono" style="font-size:11px; color:var(--accent-text); margin-top:3px; word-break:break-all">→ ${escapeHtml(ep.movePreview || ep.renamePreview)}</div>
              </div>
            </div>
          `;
        }).join('')}
      </div>
    </div>
  ` : `
    <div class="card">
      <div class="section-head">
        <span class="section-title">路径变更预览（Diff）</span>
        <button class="btn btn-sm" onclick="switchTab('settings')">修改模板</button>
      </div>
      <div style="display:flex; flex-direction:column; gap:8px" class="mono">
        <div class="diff-box diff-old"><span>当前</span><span>${escapeHtml(item.filePath)}</span></div>
        <div class="diff-box diff-mid"><span>重命名</span><span>${escapeHtml(item.renamePreview)}</span></div>
        <div class="diff-box diff-new"><span>入库</span><span>${escapeHtml(item.movePreview)}</span></div>
      </div>
    </div>
  `;

  pane.innerHTML = `
    <div class="hero-wrap">
      <div class="hero-backdrop" style="${backdropStyle}"></div>
      <div class="hero-content">
        <div class="poster-large">${posterHtml}</div>
        <div class="hero-meta">
          <div class="hero-head">
            <div>
              <div class="hero-title">
                <span>${escapeHtml(meta.title)}</span>
                <span class="hero-year">(${meta.year || ''})</span>
                <span class="badge ${st.cls}">${st.text}</span>
              </div>
              <div class="hero-orig mono">${escapeHtml(meta.originalTitle)} · TMDB #${meta.id}</div>
            </div>
            <div style="display:flex; gap:8px; flex-wrap:wrap">
              <button class="btn" onclick="openEditModal('${item.id}')">编辑元数据</button>
              <button class="btn" onclick="openMatchModal('${item.id}')">重新匹配</button>
              <button class="btn" onclick="openArtworkModal('${item.id}')">更换图片</button>
            </div>
          </div>

          <div class="tag-row">
            ${meta.rating ? `<span class="tag tag-rating">★ ${meta.rating}</span>` : ''}
            ${(meta.genres || []).map(g => `<span class="tag">${escapeHtml(g)}</span>`).join('')}
            ${!isTV && item.mediaInfo ? [item.mediaInfo.resolution, item.mediaInfo.videoCodec, item.mediaInfo.audioCodec, item.mediaInfo.hdr, item.mediaInfo.source].filter(Boolean).map(t => `<span class="tag mono" style="color:var(--accent-text)">${escapeHtml(t)}</span>`).join('') : ''}
          </div>

          <p class="overview">${escapeHtml(meta.overview || '暂无简介')}</p>
        </div>
      </div>
    </div>

    <div class="detail-body">
      ${item.conflict && state.config.conflictPolicy === 'skip' ? `
        <div class="alert-warn">
          <strong style="color:var(--warn)">!</strong>
          <div>
            <div style="font-weight:600; color:var(--warn)">目标媒体目录已存在同名文件</div>
            <div style="color:var(--text-sub); margin-top:2px">执行「3. 移动入库」时将自动跳过此项目并提示，不会覆盖已有文件。</div>
          </div>
        </div>
      ` : ''}

      <div class="info-grid">
        ${infoItems.map(x => `
          <div class="info-box">
            <div class="info-k">${x.k}</div>
            <div class="info-v" title="${escapeHtml(x.v)}">${escapeHtml(x.v)}</div>
          </div>
        `).join('')}
      </div>

      ${castHtml}
      ${movieStillsHtml}
      ${pathSection}
    </div>
  `;
}

// ==================== ACTIONS ====================

async function scanCurrent() {
  const isTV = state.activeTab === 'tv';
  const sourceDir = isTV ? state.config.tvSourceDir : state.config.movieSourceDir;
  const btn = document.getElementById('btn-scan');
  btn.disabled = true;
  btn.textContent = '扫描中...';

  let pollTimer = null;
  if (sourceDir) {
    showProgress(true, `正在扫描${isTV ? '剧集' : '电影'}目录...`, 5);
    pollTimer = setInterval(async () => {
      try {
        const p = await api('/api/scan/progress');
        if (p && p.running && p.total > 0) {
          const pct = Math.min(99, Math.max(5, Math.round((p.done / p.total) * 100)));
          showProgress(true, `正在扫描${isTV ? '剧集' : '电影'} (${p.done}/${p.total} · 已发现 ${p.found} 项)：${p.current || ''}`, pct);
        }
      } catch {}
    }, 250);
  }

  try {
    const data = await api(isTV ? '/api/tv/scan' : '/api/movies/scan', {
      method: 'POST',
      body: JSON.stringify({ sourceDir: sourceDir || '' }),
    });
    if (isTV) {
      state.tvShows = data.items || [];
      state.checkedTV = new Set();
      state.selectedTVId = state.tvShows[0]?.id || null;
    } else {
      state.movies = data.items || [];
      state.checkedMovies = new Set();
      state.selectedMovieId = state.movies[0]?.id || null;
    }
    updateSidebar();
    renderFilterPills();
    renderList();
    renderDetail();
    if (!sourceDir) {
      showToast(`${isTV ? '剧集' : '电影'}源目录为空，列表已清空`);
    } else {
      showToast(`扫描完成：共发现 ${(data.items || []).length} 个${isTV ? '剧集' : '电影'}项目`);
    }
  } catch (err) {
    showToast(err.message);
  } finally {
    if (pollTimer) clearInterval(pollTimer);
    showProgress(false);
    btn.disabled = false;
    btn.textContent = '扫描目录';
  }
}

async function scrapeSingle(id) {
  const isTV = state.activeTab === 'tv';
  showProgress(true, '正在匹配 TMDB 并写入 NFO 与图片...', 40);
  try {
    const data = await api(isTV ? '/api/tv/scrape' : '/api/movies/scrape', {
      method: 'POST',
      body: JSON.stringify({ id }),
    });
    applyListUpdate(isTV, data.items);
    if (data.error) showToast(data.error);
    else showToast('刮削完成：已写入 NFO 并下载图片');
  } catch (err) {
    showToast(err.message);
  } finally {
    showProgress(false);
    loadHistory(true);
  }
}

async function runStep(step) {
  if (state.busy) return;
  const isTV = state.activeTab === 'tv';
  const checkedIds = Array.from(currentCheckedSet());
  const ids = checkedIds.length > 0
    ? checkedIds
    : (currentSelectedId() ? [currentSelectedId()] : []);
  if (ids.length === 0) {
    showToast('请先在左侧选择要处理的项目');
    return;
  }

  const endpointMap = {
    scrape: isTV ? '/api/tv/scrape' : '/api/movies/scrape',
    rename: isTV ? '/api/tv/rename' : '/api/movies/rename',
    move: isTV ? '/api/tv/move' : '/api/movies/move',
  };
  const labelMap = {
    scrape: '第 1 步 · 匹配 TMDB、写入 NFO 与下载图片',
    rename: '第 2 步 · 按自定义模板重命名文件与伴随元数据',
    move: '第 3 步 · 移动至目标媒体目录并清理空文件夹',
  };

  state.busy = true;
  showProgress(true, `${labelMap[step]} (0/${ids.length})`, 2);
  let lastErr = '';
  let currentIdx = 0;
  let movePollTimer = null;

  if (step === 'move') {
    movePollTimer = setInterval(async () => {
      try {
        const p = await api('/api/move/progress');
        if (!p || !p.running) return;
        const itemRatio = p.totalBytes > 0 ? Math.min(0.99, p.doneBytes / p.totalBytes) : 0.05;
        const pct = Math.min(99, Math.max(2, Math.round(((currentIdx + itemRatio) / ids.length) * 100)));
        const fileStep = p.filesTotal > 1 ? ` · 第 ${Math.min(p.filesDone + 1, p.filesTotal)}/${p.filesTotal} 集` : '';
        const sizeInfo = p.totalBytes > 0
          ? ` · ${formatBytes(p.doneBytes)} / ${formatBytes(p.totalBytes)}`
          : '';
        const speedInfo = p.speedBps > 0 ? ` (${formatBytes(p.speedBps)}/s)` : '';
        const curName = p.current ? ` ${p.current}` : '';
        showProgress(true, `正在移动${curName}${fileStep}${sizeInfo}${speedInfo}`, pct);
      } catch {}
    }, 350);
  }

  try {
    for (let i = 0; i < ids.length; i++) {
      currentIdx = i;
      const startPct = Math.max(2, Math.round((i / ids.length) * 100));
      showProgress(true, `${labelMap[step]} (${i + 1}/${ids.length})`, startPct);
      const data = await api(endpointMap[step], {
        method: 'POST',
        body: JSON.stringify({ ids: [ids[i]] }),
      });
      applyListUpdate(isTV, data.items);
      if (data.error) lastErr = data.error;
      const donePct = Math.round(((i + 1) / ids.length) * 100);
      showProgress(true, `${labelMap[step]} (${i + 1}/${ids.length})`, donePct);
    }
    if (lastErr) showToast(`执行完成（部分提示）：${lastErr}`);
    else showToast(`${labelMap[step]} 全部完成！`);
  } catch (err) {
    showToast(err.message);
  } finally {
    if (movePollTimer) clearInterval(movePollTimer);
    state.busy = false;
    showProgress(false);
    loadHistory(true);
  }
}

function applyListUpdate(isTV, items) {
  if (!items) return;
  const validIds = new Set(items.map(i => i.id));
  if (isTV) {
    state.tvShows = items;
    state.checkedTV = new Set([...state.checkedTV].filter(id => validIds.has(id)));
    if (!validIds.has(state.selectedTVId)) {
      state.selectedTVId = items[0]?.id || null;
    }
  } else {
    state.movies = items;
    state.checkedMovies = new Set([...state.checkedMovies].filter(id => validIds.has(id)));
    if (!validIds.has(state.selectedMovieId)) {
      state.selectedMovieId = items[0]?.id || null;
    }
  }
  updateSidebar();
  renderFilterPills();
  renderList();
  renderDetail();
}

function showProgress(visible, text = '', pct = 0) {
  const wrap = document.getElementById('progress-wrap');
  wrap.classList.toggle('hidden', !visible);
  if (visible) {
    document.getElementById('progress-label').textContent = text;
    document.getElementById('progress-pct').textContent = `${pct}%`;
    document.getElementById('progress-fill').style.width = `${pct}%`;
  }
}

// ==================== MANUAL MATCH & ARTWORK ====================

function openModal(id) {
  document.getElementById(id).classList.remove('hidden');
}

function closeModal(id) {
  document.getElementById(id).classList.add('hidden');
}

function openMatchModal(itemId) {
  state.modalItemId = itemId;
  state.matchSource = 'tmdb';
  updateMatchSourceUI();
  const item = currentItems().find(i => i.id === itemId);
  if (!item) return;
  const isTV = state.activeTab === 'tv';
  document.getElementById('match-modal-title').textContent = isTV ? '手动搜索匹配（剧集）' : '手动搜索匹配（电影）';
  document.getElementById('match-modal-sub').textContent = item.fileName || item.dirName;
  document.getElementById('match-search-input').value = item.meta?.title || item.parsedTitle || '';
  document.getElementById('match-results').innerHTML = '';
  openModal('modal-match');
  runManualSearch();
}

function switchMatchSource(src) {
  state.matchSource = src;
  updateMatchSourceUI();
  runManualSearch();
}

function updateMatchSourceUI() {
  const isDouban = state.matchSource === 'douban';
  document.getElementById('match-src-tmdb').className = isDouban ? 'btn btn-sm' : 'btn btn-soft btn-sm';
  document.getElementById('match-src-douban').className = isDouban ? 'btn btn-soft btn-sm' : 'btn btn-sm';
  document.getElementById('match-search-input').placeholder = isDouban
    ? '输入片名、豆瓣 ID 或粘贴豆瓣链接...'
    : '输入片名或直接输入 TMDB ID...';
}

async function runManualSearch() {
  const query = document.getElementById('match-search-input').value.trim();
  const isTV = state.activeTab === 'tv';
  const box = document.getElementById('match-results');
  if (!query) return;

  if (state.matchSource === 'douban') {
    box.innerHTML = '<div style="font-size:12px; color:var(--text-muted)">正在搜索豆瓣...</div>';
    try {
      const data = await api(`/api/douban/search?query=${encodeURIComponent(query)}`);
      const results = data.results || [];
      if (results.length === 0) {
        box.innerHTML = '<div style="font-size:12px; color:var(--text-muted)">豆瓣未找到结果，可直接输入豆瓣条目 ID 或链接</div>';
        return;
      }
      box.innerHTML = results.map(r => `
        <div class="card" style="padding:10px 12px; display:flex; gap:12px; align-items:center">
          <div class="poster-thumb">${r.image ? `<img src="/api/douban/image?url=${encodeURIComponent(r.image)}" alt="" />` : '豆'}</div>
          <div style="flex:1; min-width:0">
            <div style="font-size:13px; font-weight:600">${escapeHtml(r.title)} <span style="font-weight:400; color:var(--text-muted)">(${r.year || '-'})</span></div>
            <div class="mono" style="font-size:11px; color:var(--text-muted)">${escapeHtml(r.originalTitle || '')} · 豆瓣 #${escapeHtml(r.id)}</div>
          </div>
          <button class="btn btn-primary btn-sm" onclick="applyDoubanMatch('${escapeJs(r.id)}')">选用并刮削</button>
        </div>
      `).join('');
    } catch (err) {
      box.innerHTML = `<div style="font-size:12px; color:var(--err)">${escapeHtml(err.message)}</div>`;
    }
    return;
  }

  box.innerHTML = '<div style="font-size:12px; color:var(--text-muted)">正在搜索 TMDB...</div>';
  try {
    const data = await api(`/api/tmdb/search?type=${isTV ? 'tv' : 'movie'}&query=${encodeURIComponent(query)}`);
    const results = data.results || [];
    if (results.length === 0) {
      box.innerHTML = '<div style="font-size:12px; color:var(--text-muted)">未找到匹配结果，可尝试英文原名、TMDB ID 或切换上方「豆瓣」搜索</div>';
      return;
    }
    box.innerHTML = results.map(r => `
      <div class="card" style="padding:10px 12px; display:flex; gap:12px; align-items:center">
        <div class="poster-thumb">${r.posterPath ? `<img src="${imgUrl(r.posterPath, 'w185')}" alt="" />` : '?'}</div>
        <div style="flex:1; min-width:0">
          <div style="font-size:13px; font-weight:600">${escapeHtml(r.title)} <span style="font-weight:400; color:var(--text-muted)">(${r.year || '-'})</span></div>
          <div class="mono" style="font-size:11px; color:var(--text-muted)">${escapeHtml(r.originalTitle)} · TMDB #${r.id} · ★ ${r.rating || '-'}</div>
          <div style="font-size:11px; color:var(--text-sub); margin-top:3px; overflow:hidden; display:-webkit-box; -webkit-line-clamp:2; -webkit-box-orient:vertical">${escapeHtml(r.overview || '')}</div>
        </div>
        <button class="btn btn-primary btn-sm" onclick="applyManualMatch(${r.id})">选用并刮削</button>
      </div>
    `).join('');
  } catch (err) {
    box.innerHTML = `<div style="font-size:12px; color:var(--err)">${escapeHtml(err.message)}</div>`;
  }
}

async function applyDoubanMatch(doubanId) {
  const isTV = state.activeTab === 'tv';
  closeModal('modal-match');
  showProgress(true, '正在从豆瓣拉取元数据与海报并写入 NFO...', 55);
  try {
    const data = await api(isTV ? '/api/tv/scrape-douban' : '/api/movies/scrape-douban', {
      method: 'POST',
      body: JSON.stringify({ id: state.modalItemId, doubanId }),
    });
    applyListUpdate(isTV, data.items);
    showToast('已从豆瓣拉取元数据并写入本地 NFO');
  } catch (err) {
    showToast(err.message);
  } finally {
    showProgress(false);
    loadHistory(true);
  }
}

async function applyManualMatch(tmdbId) {
  const isTV = state.activeTab === 'tv';
  closeModal('modal-match');
  showProgress(true, '正在按所选 TMDB ID 刮削元数据与图片...', 55);
  try {
    const data = await api(isTV ? '/api/tv/scrape' : '/api/movies/scrape', {
      method: 'POST',
      body: JSON.stringify({ id: state.modalItemId, tmdbId }),
    });
    applyListUpdate(isTV, data.items);
    showToast('已更新匹配并重新写入 NFO 与图片');
  } catch (err) {
    showToast(err.message);
  } finally {
    showProgress(false);
    loadHistory(true);
  }
}

function openEditModal(itemId) {
  state.modalItemId = itemId;
  const item = currentItems().find(i => i.id === itemId);
  if (!item) return;
  const isTV = state.activeTab === 'tv';
  const m = item.meta || {
    title: item.parsedTitle || '',
    originalTitle: '',
    year: item.parsedYear || 0,
    rating: 0,
    genres: [],
    countries: [],
    cast: [],
  };

  document.getElementById('edit-modal-title').textContent = isTV ? '编辑剧集元数据' : '编辑电影元数据';

  const eps = isTV ? (item.episodes || []) : [];
  const initRes = isTV
    ? (item.mediaInfo?.resolution || eps.find(e => e.mediaInfo?.resolution)?.mediaInfo?.resolution || '')
    : (item.mediaInfo?.resolution || '');
  const initVCodec = isTV
    ? (item.mediaInfo?.videoCodec || eps.find(e => e.mediaInfo?.videoCodec)?.mediaInfo?.videoCodec || '')
    : (item.mediaInfo?.videoCodec || '');
  const initACodec = isTV
    ? (item.mediaInfo?.audioCodec || eps.find(e => e.mediaInfo?.audioCodec)?.mediaInfo?.audioCodec || '')
    : (item.mediaInfo?.audioCodec || '');
  const resMissing = isTV && eps.some(e => !e.mediaInfo?.resolution);
  const vcodecMissing = isTV && eps.some(e => !e.mediaInfo?.videoCodec);
  const acodecMissing = isTV && eps.some(e => !e.mediaInfo?.audioCodec);

  const mediaSpecHtml = `
    <div style="margin-top:4px; padding-top:10px; border-top:1px solid var(--border-subtle)">
      <div style="font-size:12px; font-weight:600; margin-bottom:8px">
        媒体规格 <span style="font-weight:400; color:var(--text-muted)">（${isTV ? '用于重命名模板，保存后同步至全部分集' : '用于重命名模板 {resolution} / {video_codec} / {audio_codec}'}）</span>
      </div>
      <div style="display:grid; grid-template-columns:repeat(3, 1fr); gap:10px">
        <div class="field">
          <label>分辨率 {resolution}</label>
          <input id="ed-resolution" class="input mono" type="text" list="dl-resolution" placeholder="如 2160p / 1080p" value="${escapeHtml(initRes)}" data-orig="${escapeHtml(initRes)}" data-missing="${resMissing ? '1' : ''}" />
          <datalist id="dl-resolution">
            <option value="2160p"></option>
            <option value="1080p"></option>
            <option value="720p"></option>
            <option value="480p"></option>
          </datalist>
        </div>
        <div class="field">
          <label>视频编码 {video_codec}</label>
          <input id="ed-vcodec" class="input mono" type="text" list="dl-vcodec" placeholder="如 HEVC / H264" value="${escapeHtml(initVCodec)}" data-orig="${escapeHtml(initVCodec)}" data-missing="${vcodecMissing ? '1' : ''}" />
          <datalist id="dl-vcodec">
            <option value="HEVC"></option>
            <option value="H264"></option>
            <option value="AV1"></option>
            <option value="VP9"></option>
            <option value="MPEG2"></option>
            <option value="MPEG4"></option>
          </datalist>
        </div>
        <div class="field">
          <label>音频编码 {audio_codec}</label>
          <input id="ed-acodec" class="input mono" type="text" list="dl-acodec" placeholder="如 AAC / AC3 / DTS" value="${escapeHtml(initACodec)}" data-orig="${escapeHtml(initACodec)}" data-missing="${acodecMissing ? '1' : ''}" />
          <datalist id="dl-acodec">
            <option value="AAC"></option>
            <option value="AC3"></option>
            <option value="EAC3"></option>
            <option value="DTS"></option>
            <option value="DTS-HD MA"></option>
            <option value="TrueHD"></option>
            <option value="TrueHD Atmos"></option>
            <option value="FLAC"></option>
            <option value="Opus"></option>
            <option value="PCM"></option>
            <option value="MP3"></option>
          </datalist>
        </div>
      </div>
    </div>
  `;

  const episodesHtml = isTV ? `
    <div style="margin-top:8px; padding-top:10px; border-top:1px solid var(--border-subtle)">
      <div style="font-size:12px; font-weight:600; margin-bottom:8px">分集标题编辑（保存后同步更新单集 NFO 与重命名预览）</div>
      <div style="display:flex; flex-direction:column; gap:6px; max-height:180px; overflow-y:auto">
        ${(item.episodes || []).map((ep, idx) => {
          const code = `S${String(ep.season).padStart(2, '0')}E${String(ep.episode).padStart(2, '0')}`;
          return `
            <div style="display:flex; align-items:center; gap:8px">
              <span class="mono" style="font-size:11px; color:var(--text-muted); width:54px; flex-shrink:0">${code}</span>
              <input class="input edit-ep-title" data-idx="${idx}" type="text" value="${escapeHtml(ep.meta?.name || '')}" placeholder="输入单集标题..." />
            </div>
          `;
        }).join('')}
      </div>
    </div>
  ` : '';

  document.getElementById('edit-modal-body').innerHTML = `
    <div class="form-grid-2">
      <div class="field">
        <label>标题（主片名）</label>
        <input id="ed-title" class="input" type="text" value="${escapeHtml(m.title || '')}" />
      </div>
      <div class="field">
        <label>原标题</label>
        <input id="ed-orig" class="input" type="text" value="${escapeHtml(m.originalTitle || '')}" />
      </div>
      <div class="field">
        <label>年份</label>
        <input id="ed-year" class="input mono" type="number" value="${m.year || ''}" />
      </div>
      <div class="field">
        <label>${isTV ? '首播日期' : '上映日期'}</label>
        <input id="ed-date" class="input mono" type="text" placeholder="YYYY-MM-DD" value="${escapeHtml((isTV ? m.firstAirDate : m.releaseDate) || '')}" />
      </div>
      <div class="field">
        <label>${isTV ? '连载状态' : '片长（分钟）'}</label>
        ${isTV
          ? `<input id="ed-extra" class="input" type="text" value="${escapeHtml(m.status || '')}" />`
          : `<input id="ed-extra" class="input mono" type="number" value="${m.runtime || ''}" />`
        }
      </div>
      <div class="field">
        <label>评分 (0 - 10)</label>
        <input id="ed-rating" class="input mono" type="number" step="0.1" value="${m.rating || ''}" />
      </div>
      <div class="field">
        <label>IMDb ID</label>
        <input id="ed-imdb" class="input mono" type="text" placeholder="tt1234567" value="${escapeHtml(m.imdbId || '')}" />
      </div>
      <div class="field">
        <label>${isTV ? '播出平台（逗号分隔）' : '分级 (MPAA)'}</label>
        ${isTV
          ? `<input id="ed-net-cert" class="input" type="text" value="${escapeHtml((m.networks || []).join(', '))}" />`
          : `<input id="ed-net-cert" class="input" type="text" value="${escapeHtml(m.certification || '')}" />`
        }
      </div>
      <div class="field">
        <label>类型（逗号分隔）</label>
        <input id="ed-genres" class="input" type="text" value="${escapeHtml((m.genres || []).join(', '))}" />
      </div>
      <div class="field">
        <label>导演（逗号分隔）</label>
        <input id="ed-crew" class="input" type="text" value="${escapeHtml(((isTV ? m.creators : m.directors) || []).join(', '))}" />
      </div>
      <div class="field">
        <label>国家 / 地区（逗号分隔）</label>
        <input id="ed-countries" class="input" type="text" value="${escapeHtml((m.countries || []).join(', '))}" />
      </div>
      <div class="field">
        <label>标语 (Tagline)</label>
        <input id="ed-tagline" class="input" type="text" value="${escapeHtml(m.tagline || '')}" />
      </div>
    </div>

    <div class="field">
      <label>简介</label>
      <textarea id="ed-overview" class="input" rows="4" style="resize:vertical">${escapeHtml(m.overview || '')}</textarea>
    </div>

    ${mediaSpecHtml}

    ${episodesHtml}
  `;

  openModal('modal-edit');
}

function splitTags(str) {
  return String(str || '').split(/[,，/]/).map(s => s.trim()).filter(Boolean);
}

async function saveEditMeta() {
  const isTV = state.activeTab === 'tv';
  const item = currentItems().find(i => i.id === state.modalItemId);
  if (!item) return;

  const meta = {
    title: document.getElementById('ed-title').value.trim(),
    originalTitle: document.getElementById('ed-orig').value.trim(),
    year: parseInt(document.getElementById('ed-year').value, 10) || 0,
    rating: parseFloat(document.getElementById('ed-rating').value) || 0,
    imdbId: document.getElementById('ed-imdb').value.trim(),
    tagline: document.getElementById('ed-tagline').value.trim(),
    overview: document.getElementById('ed-overview').value.trim(),
    genres: splitTags(document.getElementById('ed-genres').value),
    countries: splitTags(document.getElementById('ed-countries').value),
  };

  const resEl = document.getElementById('ed-resolution');
  const vcodecEl = document.getElementById('ed-vcodec');
  const acodecEl = document.getElementById('ed-acodec');
  const resVal = resEl.value.trim();
  const vcodecVal = vcodecEl.value.trim();
  const acodecVal = acodecEl.value.trim();

  if (isTV) {
    if (resVal !== (resEl.dataset.orig || '') || (resEl.dataset.missing === '1' && resVal !== '')) {
      meta.resolution = resVal;
    }
    if (vcodecVal !== (vcodecEl.dataset.orig || '') || (vcodecEl.dataset.missing === '1' && vcodecVal !== '')) {
      meta.videoCodec = vcodecVal;
    }
    if (acodecVal !== (acodecEl.dataset.orig || '') || (acodecEl.dataset.missing === '1' && acodecVal !== '')) {
      meta.audioCodec = acodecVal;
    }
    meta.firstAirDate = document.getElementById('ed-date').value.trim();
    meta.status = document.getElementById('ed-extra').value.trim();
    meta.networks = splitTags(document.getElementById('ed-net-cert').value);
    meta.creators = splitTags(document.getElementById('ed-crew').value);
    meta.episodes = Array.from(document.querySelectorAll('.edit-ep-title')).map(el => {
      const ep = item.episodes[Number(el.dataset.idx)];
      return {
        filePath: ep.filePath,
        name: el.value.trim(),
      };
    });
  } else {
    meta.resolution = resVal;
    meta.videoCodec = vcodecVal;
    meta.audioCodec = acodecVal;
    meta.releaseDate = document.getElementById('ed-date').value.trim();
    meta.runtime = parseInt(document.getElementById('ed-extra').value, 10) || 0;
    meta.certification = document.getElementById('ed-net-cert').value.trim();
    meta.directors = splitTags(document.getElementById('ed-crew').value);
    meta.studios = item.meta?.studios || [];
  }

  try {
    const data = await api(isTV ? '/api/tv/meta' : '/api/movies/meta', {
      method: 'PUT',
      body: JSON.stringify({ id: item.id, meta }),
    });
    closeModal('modal-edit');
    applyListUpdate(isTV, data.items);
    loadHistory(true);
    showToast('元数据已保存并写入本地 NFO');
  } catch (err) {
    showToast(err.message);
  }
}

async function loadMovieStills(itemId) {
  const item = state.movies.find(i => i.id === itemId);
  if (!item || !item.meta) return;
  showProgress(true, '正在从 TMDB 加载电影剧照...', 45);
  try {
    const qs = new URLSearchParams({
      type: 'movie',
      id: String(item.meta.id || 0),
      query: item.meta.title || item.parsedTitle || '',
      year: String(item.meta.year || item.parsedYear || 0),
    });
    const data = await api(`/api/tmdb/artwork?${qs.toString()}`);
    item.meta.posters = data.posters || item.meta.posters || [];
    item.meta.backdrops = data.backdrops || [];
    if (!item.meta.id && data.tmdbId) item.meta.id = data.tmdbId;
    renderDetail();
    if (item.meta.backdrops.length === 0) showToast('TMDB 暂无更多剧照');
  } catch (err) {
    showToast(err.message);
  } finally {
    showProgress(false);
  }
}

async function setMovieBackdrop(itemId, filePath) {
  const item = state.movies.find(i => i.id === itemId);
  if (!item || !item.meta) return;
  if (item.meta.backdropPath === filePath) return;
  showProgress(true, '正在下载并更新 fanart.jpg...', 60);
  try {
    const data = await api('/api/movies/scrape', {
      method: 'POST',
      body: JSON.stringify({
        id: item.id,
        tmdbId: item.meta.id,
        posterPath: item.meta.posterPath || '',
        backdropPath: filePath,
      }),
    });
    applyListUpdate(false, data.items);
    showToast('已更新电影背景图 fanart.jpg');
  } catch (err) {
    showToast(err.message);
  } finally {
    showProgress(false);
  }
}

async function openArtworkModal(itemId) {
  state.modalItemId = itemId;
  state.artworkTab = 'poster';
  document.getElementById('art-tab-poster').className = 'btn btn-soft';
  document.getElementById('art-tab-backdrop').className = 'btn';
  openModal('modal-artwork');

  const item = currentItems().find(i => i.id === itemId);
  if (!item || !item.meta) return;

  const hasPosters = (item.meta.posters || []).length > 0;
  const hasBackdrops = (item.meta.backdrops || []).length > 0;
  if (!hasPosters && !hasBackdrops) {
    const grid = document.getElementById('artwork-grid');
    grid.innerHTML = '<div style="font-size:12px; color:var(--text-muted); grid-column:1/-1">正在从 TMDB 获取可选海报与背景图...</div>';
    try {
      const isTV = state.activeTab === 'tv';
      const qs = new URLSearchParams({
        type: isTV ? 'tv' : 'movie',
        id: String(item.meta.id || 0),
        query: item.meta.title || item.parsedTitle || '',
        year: String(item.meta.year || item.parsedYear || 0),
      });
      const data = await api(`/api/tmdb/artwork?${qs.toString()}`);
      item.meta.posters = data.posters || [];
      item.meta.backdrops = data.backdrops || [];
      if (!item.meta.id && data.tmdbId) {
        item.meta.id = data.tmdbId;
      }
    } catch (err) {
      grid.innerHTML = `<div style="font-size:12px; color:var(--err); grid-column:1/-1">${escapeHtml(err.message)}</div>`;
      return;
    }
  }
  renderArtworkGrid();
}

function switchArtworkTab(tab) {
  state.artworkTab = tab;
  document.getElementById('art-tab-poster').className = tab === 'poster' ? 'btn btn-soft' : 'btn';
  document.getElementById('art-tab-backdrop').className = tab === 'backdrop' ? 'btn btn-soft' : 'btn';
  renderArtworkGrid();
}

function renderArtworkGrid() {
  const item = currentItems().find(i => i.id === state.modalItemId);
  const grid = document.getElementById('artwork-grid');
  if (!item || !item.meta) return;
  const isPoster = state.artworkTab === 'poster';
  const list = isPoster ? (item.meta.posters || []) : (item.meta.backdrops || []);
  const currentPath = isPoster ? item.meta.posterPath : item.meta.backdropPath;
  if (list.length === 0) {
    grid.innerHTML = '<div style="font-size:12px; color:var(--text-muted)">TMDB 暂无更多可选图片</div>';
    return;
  }
  grid.innerHTML = list.map(opt => `
    <div class="artwork-option ${opt.filePath === currentPath ? 'active' : ''}" onclick="applyArtwork('${opt.filePath}')">
      <img src="${imgUrl(opt.filePath, isPoster ? 'w342' : 'w500')}" alt="" loading="lazy" />
      <div class="mono" style="padding:4px 6px; font-size:10px; color:var(--text-muted)">${opt.width}×${opt.height} ${opt.lang || ''}</div>
    </div>
  `).join('');
}

async function applyArtwork(filePath) {
  const isTV = state.activeTab === 'tv';
  const item = currentItems().find(i => i.id === state.modalItemId);
  if (!item || !item.meta) return;
  const payload = {
    id: item.id,
    tmdbId: item.meta.id,
    posterPath: state.artworkTab === 'poster' ? filePath : item.meta.posterPath,
    backdropPath: state.artworkTab === 'backdrop' ? filePath : item.meta.backdropPath,
  };
  closeModal('modal-artwork');
  showProgress(true, '正在下载新图片并更新本地文件...', 60);
  try {
    const data = await api(isTV ? '/api/tv/scrape' : '/api/movies/scrape', {
      method: 'POST',
      body: JSON.stringify(payload),
    });
    applyListUpdate(isTV, data.items);
    showToast('图片已更新');
  } catch (err) {
    showToast(err.message);
  } finally {
    showProgress(false);
  }
}

// ==================== DIRECTORY PICKER (NATIVE + WEB FALLBACK) ====================

async function chooseDirectory(title, defaultPath, onSelect) {
  if (state.info.nativeDialog) {
    try {
      const data = await api('/api/dialog/pick-dir', {
        method: 'POST',
        body: JSON.stringify({ title, defaultPath }),
      });
      if (data.path) onSelect(data.path);
      return;
    } catch (err) {
      showToast(err.message);
      return;
    }
  }
  // Web / NAS built-in directory browser modal
  state.dirModalCallback = onSelect;
  document.getElementById('dir-modal-title').textContent = title;
  openModal('modal-dir');
  browseDir(defaultPath || '');
}

async function browseDir(path) {
  try {
    const data = await api(`/api/fs/list?path=${encodeURIComponent(path || '')}`);
    state.dirModalCurrent = data.current || '';
    state.dirModalParent = data.parent || '';
    document.getElementById('dir-modal-current').textContent = state.dirModalCurrent || '根目录 / 磁盘列表';
    document.getElementById('dir-modal-input').value = state.dirModalCurrent;

    const listEl = document.getElementById('dir-modal-list');
    const entries = data.entries || [];
    if (entries.length === 0) {
      listEl.innerHTML = '<div style="font-size:12px; color:var(--text-muted); padding:12px">此目录下没有子文件夹</div>';
      return;
    }
    listEl.innerHTML = entries.map(e => `
      <button class="btn" style="justify-content:flex-start; width:100%" onclick="browseDir('${escapeJs(e.path)}')">
        <span>📁</span>
        <span class="mono">${escapeHtml(e.name)}</span>
      </button>
    `).join('');
  } catch (err) {
    showToast(err.message);
  }
}

function browseDirUp() {
  browseDir(state.dirModalParent);
}

function confirmDirModal() {
  const chosen = document.getElementById('dir-modal-input').value.trim() || state.dirModalCurrent;
  if (!chosen) return;
  closeModal('modal-dir');
  if (state.dirModalCallback) state.dirModalCallback(chosen);
}

function escapeJs(s) {
  return String(s || '').replaceAll('\\', '\\\\').replaceAll("'", "\\'");
}

async function pickSourceDir() {
  const isTV = state.activeTab === 'tv';
  const cur = isTV ? state.config.tvSourceDir : state.config.movieSourceDir;
  chooseDirectory(isTV ? '选择剧集源目录' : '选择电影源目录', cur, async (chosen) => {
    if (isTV) state.config.tvSourceDir = chosen;
    else state.config.movieSourceDir = chosen;
    await api('/api/config', { method: 'PUT', body: JSON.stringify(state.config) });
    document.getElementById('wb-source-path').textContent = chosen;
    scanCurrent();
  });
}

function pickDirForInput(inputId, title) {
  const input = document.getElementById(inputId);
  chooseDirectory(title, input.value, (chosen) => {
    input.value = chosen;
    updateTemplatePreviews();
  });
}

// ==================== HISTORY & SETTINGS ====================

async function loadHistory(silent = false) {
  try {
    const data = await api('/api/history');
    state.history = data.items || [];
    updateSidebar();
    if (!silent) renderHistory();
  } catch {}
}

function renderHistory() {
  const el = document.getElementById('history-list');
  if (state.history.length === 0) {
    el.innerHTML = '<div class="card empty-state" style="min-height:160px">暂无执行记录</div>';
    return;
  }
  el.innerHTML = state.history.map(h => {
    const cls = h.status === 'success' ? 'badge-ok' : h.status === 'skipped' ? 'badge-warn' : 'badge-err';
    const label = h.status === 'success' ? '成功' : h.status === 'skipped' ? '已跳过' : '失败';
    return `
      <div class="card" style="padding:12px 14px">
        <div style="display:flex; align-items:center; gap:8px; flex-wrap:wrap">
          <span class="badge ${cls}">${label}</span>
          <span style="font-weight:600; font-size:13px">${escapeHtml(h.title)}</span>
          <span class="mono" style="font-size:11px; color:var(--text-muted)">${escapeHtml(h.time)}</span>
        </div>
        <div class="mono" style="font-size:11.5px; color:var(--text-sub); margin-top:5px; word-break:break-all">${escapeHtml(h.detail)}</div>
      </div>
    `;
  }).join('');
}

async function clearHistory() {
  await api('/api/history', { method: 'DELETE' });
  state.history = [];
  updateSidebar();
  renderHistory();
  showToast('已清空执行记录');
}

async function clearSourceDir() {
  const isTV = state.activeTab === 'tv';
  if (isTV) state.config.tvSourceDir = '';
  else state.config.movieSourceDir = '';
  try {
    state.config = await api('/api/config', { method: 'PUT', body: JSON.stringify(state.config) });
    document.getElementById('wb-source-path').textContent = '未选择源目录';
    applyListUpdate(isTV, []);
    showToast(`已清空${isTV ? '剧集' : '电影'}源目录与列表`);
  } catch (err) {
    showToast(err.message);
  }
}

async function setWorkbenchTargetDir(newDir) {
  const isTV = state.activeTab === 'tv';
  if (isTV) state.config.tvTargetDir = newDir;
  else state.config.movieTargetDir = newDir;
  try {
    state.config = await api('/api/config', { method: 'PUT', body: JSON.stringify(state.config) });
    document.getElementById('wb-target-path').textContent = newDir || '未选择目标目录';
    const data = await api(isTV ? '/api/tv' : '/api/movies');
    applyListUpdate(isTV, data.items);
    showToast(newDir ? `已切换目标目录：${newDir}` : '已清空目标目录');
  } catch (err) {
    showToast(err.message);
  }
}

function pickWorkbenchTargetDir() {
  const isTV = state.activeTab === 'tv';
  const cur = isTV ? state.config.tvTargetDir : state.config.movieTargetDir;
  chooseDirectory(isTV ? '选择剧集目标目录' : '选择电影目标目录', cur, (chosen) => {
    setWorkbenchTargetDir(chosen);
  });
}

function clearWorkbenchTargetDir() {
  setWorkbenchTargetDir('');
}

function clearDirInput(inputId) {
  const el = document.getElementById(inputId);
  if (el) {
    el.value = '';
    updateTemplatePreviews();
  }
}

function syncSettingsForm() {
  const c = state.config;
  document.getElementById('cfg-movie-src').value = c.movieSourceDir || '';
  document.getElementById('cfg-movie-dir').value = c.movieTargetDir || '';
  document.getElementById('cfg-movie-tpl').value = c.movieTemplate || '';
  document.getElementById('cfg-tv-src').value = c.tvSourceDir || '';
  document.getElementById('cfg-tv-dir').value = c.tvTargetDir || '';
  document.getElementById('cfg-tv-tpl').value = c.tvTemplate || '';
  document.getElementById('cfg-tmdb-key').value = c.tmdbApiKey || '';
  document.getElementById('cfg-douban-cookie').value = c.doubanCookie || '';
  document.getElementById('cfg-lang').value = c.language || 'zh-CN';
  document.getElementById('cfg-proxy-type').value = c.proxyType || 'none';
  document.getElementById('cfg-proxy-url').value = c.proxyUrl || '';
  document.getElementById('cfg-nfo').checked = !!c.generateNfo;
  document.getElementById('cfg-poster').checked = !!c.downloadPoster;
  document.getElementById('cfg-fanart').checked = !!c.downloadFanart;
  document.getElementById('cfg-season-poster').checked = !!c.downloadSeasonPoster;
  document.getElementById('cfg-ep-thumb').checked = !!c.downloadEpisodeThumb;
  document.getElementById('cfg-clean-empty').checked = !!c.cleanEmptyDirs;
  document.getElementById('cfg-conflict').value = c.conflictPolicy || 'skip';
  updateTemplatePreviews();
}

function updateTemplatePreviews() {
  const sep = state.info.os === 'windows' ? '\\' : '/';
  const mDir = (document.getElementById('cfg-movie-dir').value || (sep === '\\' ? 'E:\\Media\\Movies' : '/media/movies')).replace(/[\\/]+$/, '');
  const mTpl = document.getElementById('cfg-movie-tpl').value || '{title} ({year})/{title} ({year}).{ext}';
  const mRel = mTpl
    .replaceAll('{title}', '星际穿越')
    .replaceAll('{original_title}', 'Interstellar')
    .replaceAll('{year}', '2014')
    .replaceAll('{tmdb_id}', '157336')
    .replaceAll('{resolution}', '2160p')
    .replaceAll('{video_codec}', 'HEVC')
    .replaceAll('{audio_codec}', 'TrueHD Atmos')
    .replaceAll('{hdr}', 'HDR')
    .replaceAll('{source}', 'BluRay')
    .replaceAll('{ext}', 'mkv')
    .replaceAll('/', sep);
  document.getElementById('preview-movie-tpl').textContent = `${mDir}${sep}${mRel}`;

  const tDir = (document.getElementById('cfg-tv-dir').value || (sep === '\\' ? 'E:\\Media\\TV' : '/media/tv')).replace(/[\\/]+$/, '');
  const tTpl = document.getElementById('cfg-tv-tpl').value || '{title} ({year})/Season {season:02d}/{title} S{season:02d}E{episode:02d} - {episode_title}.{ext}';
  const tRel = tTpl
    .replaceAll('{title}', '人生切割术')
    .replaceAll('{original_title}', 'Severance')
    .replaceAll('{year}', '2022')
    .replaceAll('{tmdb_id}', '95396')
    .replaceAll('{season:02d}', '01')
    .replaceAll('{season}', '1')
    .replaceAll('{episode:02d}', '01')
    .replaceAll('{episode}', '1')
    .replaceAll('{episode_title}', '关于地狱的好消息')
    .replaceAll('{resolution}', '2160p')
    .replaceAll('{video_codec}', 'HEVC')
    .replaceAll('{audio_codec}', 'EAC3 Atmos')
    .replaceAll('{hdr}', 'DV')
    .replaceAll('{source}', 'WEB-DL')
    .replaceAll('{ext}', 'mkv')
    .replaceAll('/', sep);
  document.getElementById('preview-tv-tpl').textContent = `${tDir}${sep}${tRel}`;
}

function insertToken(inputId, token) {
  const el = document.getElementById(inputId);
  const start = el.selectionStart ?? el.value.length;
  const end = el.selectionEnd ?? el.value.length;
  el.value = el.value.slice(0, start) + token + el.value.slice(end);
  const newPos = start + token.length;
  el.focus();
  el.setSelectionRange(newPos, newPos);
  updateTemplatePreviews();
}

function resetMovieTemplate() {
  document.getElementById('cfg-movie-tpl').value = '{title} ({year})/{title} ({year}).{ext}';
  updateTemplatePreviews();
}

function resetTVTemplate() {
  document.getElementById('cfg-tv-tpl').value = '{title} ({year})/Season {season:02d}/{title} S{season:02d}E{episode:02d} - {episode_title}.{ext}';
  updateTemplatePreviews();
}

function readSettingsForm() {
  return {
    ...state.config,
    movieSourceDir: document.getElementById('cfg-movie-src').value.trim(),
    movieTargetDir: document.getElementById('cfg-movie-dir').value.trim(),
    movieTemplate: document.getElementById('cfg-movie-tpl').value.trim(),
    tvSourceDir: document.getElementById('cfg-tv-src').value.trim(),
    tvTargetDir: document.getElementById('cfg-tv-dir').value.trim(),
    tvTemplate: document.getElementById('cfg-tv-tpl').value.trim(),
    tmdbApiKey: document.getElementById('cfg-tmdb-key').value.trim(),
    doubanCookie: document.getElementById('cfg-douban-cookie').value.trim(),
    language: document.getElementById('cfg-lang').value,
    proxyType: document.getElementById('cfg-proxy-type').value,
    proxyUrl: document.getElementById('cfg-proxy-url').value.trim(),
    generateNfo: document.getElementById('cfg-nfo').checked,
    downloadPoster: document.getElementById('cfg-poster').checked,
    downloadFanart: document.getElementById('cfg-fanart').checked,
    downloadSeasonPoster: document.getElementById('cfg-season-poster').checked,
    downloadEpisodeThumb: document.getElementById('cfg-ep-thumb').checked,
    cleanEmptyDirs: document.getElementById('cfg-clean-empty').checked,
    conflictPolicy: document.getElementById('cfg-conflict').value,
  };
}

async function saveSettings() {
  try {
    const updated = await api('/api/config', {
      method: 'PUT',
      body: JSON.stringify(readSettingsForm()),
    });
    state.config = updated;
    const [moviesData, tvData] = await Promise.all([
      api('/api/movies'),
      api('/api/tv'),
    ]);
    state.movies = moviesData.items || [];
    state.tvShows = tvData.items || [];
    updateSidebar();
    showToast('配置已保存，工作台路径预览已刷新');
  } catch (err) {
    showToast(err.message);
  }
}

async function testProxy() {
  const btn = document.getElementById('btn-test-proxy');
  const msg = document.getElementById('proxy-test-msg');
  btn.disabled = true;
  btn.textContent = '测试中...';
  msg.classList.add('hidden');
  try {
    const data = await api('/api/proxy/test', {
      method: 'POST',
      body: JSON.stringify(readSettingsForm()),
    });
    msg.classList.remove('hidden');
    msg.style.background = 'var(--ok-soft)';
    msg.style.color = 'var(--ok)';
    msg.textContent = `✓ 连接 TMDB 成功！延迟 ${data.latencyMs} ms`;
    document.getElementById('tmdb-latency').textContent = `${data.latencyMs}ms`;
    document.getElementById('tmdb-dot').className = 'status-dot ok';
    document.getElementById('tmdb-status-text').textContent = 'TMDB 已连通';
  } catch (err) {
    msg.classList.remove('hidden');
    msg.style.background = 'var(--err-soft)';
    msg.style.color = 'var(--err)';
    msg.textContent = `✕ 连接失败：${err.message}`;
  } finally {
    btn.disabled = false;
    btn.textContent = '测试连接';
  }
}

// ==================== BOOTSTRAP ====================

async function init() {
  try {
    const [info, cfg, movies, tv, hist] = await Promise.all([
      api('/api/info'),
      api('/api/config'),
      api('/api/movies'),
      api('/api/tv'),
      api('/api/history'),
    ]);
    state.info = info;
    state.config = cfg;
    state.movies = movies.items || [];
    state.tvShows = tv.items || [];
    state.history = hist.items || [];

    const verStr = info.version ? ` · ${info.version}` : '';
    document.getElementById('platform-badge').textContent =
      (info.mode === 'desktop' ? `原生客户端 · ${info.os}` : `NAS Web`) + verStr;
    setTheme(cfg.theme || 'cinema', false);
    updateSidebar();
    switchTab('movies');
  } catch (err) {
    showToast('初始化失败: ' + err.message);
  }
}

init();
