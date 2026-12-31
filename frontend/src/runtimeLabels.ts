export function reasonLabel(code?: string) {
  const reasons: Record<string, string> = {
    adapter_unavailable: '适配器不可用', unsupported: '当前接入未实现此能力', forbidden: '当前账号无操作权限',
    device_disabled: '设备已停用', root_disabled: '通讯根已停用', read_only: '属性只读',
    invalid_value: '采样值无效', unknown_unit: '采样单位无效', query_failed: '采集失败',
    incomplete_online_list: '在线名单不完整', remote_removed: '远端设备已移除', device_rejected: '设备拒绝',
    version_mismatch: '设备回报版本与目标版本不一致', value_mismatch: '实际值与期望值不一致，请重新同步',
    no_readback: '未收到设备确认', result_unavailable: '无法取回回执，执行结果未知', timeout: '等待设备回执超时',
  }
  return code ? reasons[code] ?? code : '—'
}

export function sourceLabel(source?: number) {
  return ['—', '设备推送', '主动查询', '手工录入', '命令回读'][source ?? 0] ?? String(source)
}

export function reporterLabel(reporter?: number) {
  return ['—', '设备', '平台', '操作人'][reporter ?? 0] ?? String(reporter)
}

export function outcomeLabel(outcome: string) {
  const labels: Record<string, string> = { complete: '采集完成', partial: '部分完成', unknown: '采集无结论', removed: '远端设备已移除' }
  return labels[outcome] ?? outcome
}

export function propertySource(source?: string) {
  const labels: Record<string, string> = { device_report: '设备上报', device_registry: '设备档案', product_params: '产品参数' }
  return source ? labels[source] ?? source : '—'
}

export function syncLabel(state?: number) {
  return ['未设置', '待同步', '已同步', '同步失败'][state ?? 0] ?? String(state)
}

export function callLabel(status: string, errorCode?: string) {
  if (errorCode === 'result_unavailable') return '执行结果未知'
  const labels: Record<string, string> = { pending: '待发送', sent: '已发送', accepted: '已受理 · 等待回执', success: '执行成功', failed: '执行失败', timeout: '超时 · 结果未知' }
  return labels[status] ?? status
}
