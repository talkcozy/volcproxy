package web

const indexHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>VolcProxy 管理面板</title>
<style>
* { margin: 0; padding: 0; box-sizing: border-box; }
body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background: #0f1117; color: #e1e4e8; min-height: 100vh; }
.container { max-width: 1100px; margin: 0 auto; padding: 24px; }
header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 32px; padding-bottom: 16px; border-bottom: 1px solid #21262d; }
header h1 { font-size: 22px; font-weight: 600; color: #f0f6fc; }
.summary { display: flex; gap: 8px; align-items: center; font-size: 14px; color: #8b949e; }
.summary .used { color: #58a6ff; font-weight: 600; font-size: 16px; }
.card { background: #161b22; border: 1px solid #21262d; border-radius: 8px; margin-bottom: 20px; overflow: hidden; }
.card-header { padding: 14px 18px; border-bottom: 1px solid #21262d; font-size: 14px; font-weight: 600; color: #f0f6fc; display: flex; justify-content: space-between; align-items: center; }
.card-body { padding: 16px 18px; }
.model-row { display: flex; align-items: center; padding: 10px 0; border-bottom: 1px solid #21262d; gap: 12px; }
.model-row:last-child { border-bottom: none; }
.model-name { flex: 1; font-size: 13px; font-family: monospace; color: #c9d1d9; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.model-stats { font-size: 12px; color: #8b949e; width: 120px; text-align: right; }
.progress-wrap { width: 200px; }
.progress-bar { height: 6px; background: #21262d; border-radius: 3px; overflow: hidden; }
.progress-fill { height: 100%; border-radius: 3px; transition: width 0.5s ease; }
.fill-ok { background: linear-gradient(90deg, #238636, #2ea043); }
.fill-warn { background: linear-gradient(90deg, #d29922, #e3b341); }
.fill-full { background: linear-gradient(90deg, #da3633, #f85149); }
.status-badge { font-size: 11px; padding: 2px 8px; border-radius: 10px; font-weight: 500; }
.status-available { background: #0d1117; color: #3fb950; border: 1px solid #238636; }
.status-exhausted { background: #0d1117; color: #f85149; border: 1px solid #da3633; }
.key-row { display: flex; align-items: center; padding: 8px 0; border-bottom: 1px solid #21262d; gap: 12px; }
.key-row:last-child { border-bottom: none; }
.key-suffix { font-family: monospace; font-size: 14px; color: #c9d1d9; }
.key-status { font-size: 12px; }
.btn { padding: 4px 12px; border-radius: 6px; border: 1px solid #30363d; background: #21262d; color: #c9d1d9; cursor: pointer; font-size: 12px; }
.btn:hover { background: #30363d; }
.btn-danger { border-color: #da3633; color: #f85149; }
.btn-danger:hover { background: #da3633; color: #fff; }
.refresh-note { font-size: 11px; color: #484f58; }
table { width: 100%; border-collapse: collapse; }
th { text-align: left; font-size: 12px; color: #8b949e; font-weight: 500; padding: 8px 0; border-bottom: 1px solid #21262d; }
td { padding: 8px 0; font-size: 13px; border-bottom: 1px solid #21262d; }
.chart-container { height: 200px; position: relative; }
.chart-bar-group { display: flex; align-items: flex-end; gap: 2px; height: 160px; padding-top: 10px; }
.chart-bar { flex: 1; min-width: 4px; border-radius: 2px 2px 0 0; transition: height 0.3s; background: #238636; position: relative; }
.chart-bar:hover { opacity: 0.8; }
.chart-labels { display: flex; justify-content: space-between; font-size: 10px; color: #484f58; margin-top: 4px; }
.empty-state { text-align: center; padding: 32px; color: #484f58; font-size: 14px; }
</style>
</head>
<body>
<div class="container">
  <header>
    <h1>VolcProxy</h1>
    <div class="summary">
      <span>今日总量:</span>
      <span class="used" id="totalUsed">-</span>
      <span>/</span>
      <span id="totalQuota">-</span>
      <span>tokens</span>
      <span class="refresh-note">(10s 刷新)</span>
    </div>
  </header>

  <div class="card">
    <div class="card-header">模型使用情况</div>
    <div class="card-body" id="modelList">
      <div class="empty-state">加载中...</div>
    </div>
  </div>

  <div class="card">
    <div class="card-header">
      <span>API Key 管理</span>
      <button class="btn" onclick="addKey()">+ 添加</button>
    </div>
    <div class="card-body" id="keyList">
      <div class="empty-state">加载中...</div>
    </div>
  </div>

  <div class="card">
    <div class="card-header">
      <span>使用趋势（最近 7 天）</span>
    </div>
    <div class="card-body">
      <div class="chart-container" id="chart">
        <div class="empty-state">加载中...</div>
      </div>
    </div>
  </div>
</div>

<script>
function fmt(n) {
  if (n >= 10000) return (n / 10000).toFixed(1) + '万';
  return n.toLocaleString();
}

async function fetchJSON(url) {
  const r = await fetch(url);
  return r.json();
}

async function refreshSummary() {
  const d = await fetchJSON('/api/stats/summary');
  document.getElementById('totalUsed').textContent = fmt(d.total_used || 0);
  document.getElementById('totalQuota').textContent = fmt(d.total_quota || 0);
}

async function refreshModels() {
  const d = await fetchJSON('/api/stats/models');
  const el = document.getElementById('modelList');
  if (!d.models || d.models.length === 0) {
    el.innerHTML = '<div class="empty-state">暂无模型数据</div>';
    return;
  }
  el.innerHTML = d.models.map(m => {
    const pct = Math.min(m.usage_percent || 0, 100);
    const fillClass = pct >= 100 ? 'fill-full' : pct >= 80 ? 'fill-warn' : 'fill-ok';
    const statusClass = m.status === 'exhausted' ? 'status-exhausted' : 'status-available';
    const statusText = m.status === 'exhausted' ? '已满' : '可用';
    return '<div class="model-row">' +
      '<div class="model-name">' + m.model_id + '</div>' +
      '<div class="model-stats">' + fmt(m.total_tokens) + ' / ' + fmt(m.daily_quota) + '</div>' +
      '<div class="progress-wrap"><div class="progress-bar"><div class="progress-fill ' + fillClass + '" style="width:' + pct + '%"></div></div></div>' +
      '<span class="status-badge ' + statusClass + '">' + statusText + '</span>' +
      '</div>';
  }).join('');
}

async function refreshKeys() {
  const d = await fetchJSON('/api/keys');
  const el = document.getElementById('keyList');
  if (!d.keys || d.keys.length === 0) {
    el.innerHTML = '<div class="empty-state">暂无 API Key</div>';
    return;
  }
  el.innerHTML = d.keys.map(k => {
    const color = k.active ? '#3fb950' : '#f85149';
    const text = k.active ? '启用' : '禁用';
    return '<div class="key-row">' +
      '<span class="key-suffix">****' + k.suffix + '</span>' +
      '<span class="key-status" style="color:' + color + '">' + text + '</span>' +
      '<button class="btn" onclick="toggleKey(\'' + k.suffix + '\')">' + (k.active ? '禁用' : '启用') + '</button>' +
      '<button class="btn btn-danger" onclick="removeKey(\'' + k.suffix + '\')">删除</button>' +
      '</div>';
  }).join('');
}

async function refreshChart() {
  const d = await fetchJSON('/api/stats/history?days=7');
  const el = document.getElementById('chart');
  if (!d.history || d.history.length === 0) {
    el.innerHTML = '<div class="empty-state">暂无历史数据</div>';
    return;
  }
  const byDate = {};
  d.history.forEach(h => {
    byDate[h.date] = (byDate[h.date] || 0) + h.total_tokens;
  });
  const dates = Object.keys(byDate).sort();
  const values = dates.map(d => byDate[d]);
  const max = Math.max(...values, 1);

  el.innerHTML = '<div class="chart-bar-group">' +
    dates.map((date, i) => {
      const h = Math.max((values[i] / max) * 160, 2);
      return '<div class="chart-bar" style="height:' + h + 'px" title="' + date + ': ' + fmt(values[i]) + ' tokens"></div>';
    }).join('') +
    '</div><div class="chart-labels"><span>' + (dates[0] || '') + '</span><span>' + (dates[dates.length-1] || '') + '</span></div>';
}

async function addKey() {
  const key = prompt('输入 API Key:');
  if (!key) return;
  await fetch('/api/keys', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify({key}) });
  refreshKeys();
}

async function toggleKey(suffix) {
  await fetch('/api/keys?suffix=' + suffix, { method: 'PUT' });
  refreshKeys();
}

async function removeKey(suffix) {
  if (!confirm('确认删除 ****' + suffix + '?')) return;
  await fetch('/api/keys?suffix=' + suffix, { method: 'DELETE' });
  refreshKeys();
}

function refreshAll() {
  refreshSummary();
  refreshModels();
  refreshKeys();
  refreshChart();
}

refreshAll();
setInterval(refreshAll, 10000);
</script>
</body>
</html>`
