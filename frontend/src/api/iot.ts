import { apiFetch } from './http'

export type I18n = Record<string, string>

export interface TelemetrySpec {
  moduleInstance: string
  identifier: string
  name: I18n
  dataType: string
  unit?: string
  historyMode: number
}

export interface ModelSummary {
  id: string
  name: I18n
  revision: string
  modules: string[]
  productParams: ProductParamDef[]
  telemetry: TelemetrySpec[]
}

export interface ParamRef {
  ref: string
  required?: boolean
}

export interface Specs {
  min?: number
  max?: number
  step?: number
  minLength?: number
  maxLength?: number
  minSize?: number
  ref?: string
  item?: { dataType?: string; structRef?: string }
  structRef?: string
}

export interface FunctionSpec {
  module?: string
  identifier: string
  name: I18n
  dataType?: string
  unit?: string
  specs?: Specs
  sourceMode?: string
  mandatory?: boolean
  history?: { mode: number; intervalSeconds?: number }
  valueSource?: string
  accessMode?: 'readOnly' | 'readWrite'
  writeMode?: 'desired'
  paramKey?: string
  callType?: string
  type?: string
  input?: ParamRef[]
  output?: ParamRef[]
  params?: ParamRef[]
  description?: I18n
  origin?: 'standard' | 'custom'
}

export interface FieldDef {
  name: I18n
  dataType: string
  unit?: string
  specs?: Specs
  description?: string
}

export interface EnumValue {
  value: number
  code: string
  name: I18n
}

export interface InstanceRule {
  kind: 'SINGLE' | 'PRODUCT_COUNT'
  min?: number
  max?: number
  countSource?: string
}

export interface ProductParamDef {
  key: string
  name: I18n
  dataType: string
  unit?: string
  required: boolean
  default?: unknown
  specs?: Specs
  description?: string
}

export interface ActionDef {
  key: string
  name: I18n
  service: string
  priority: number
  waitForSuccess: boolean
  editor?: string
  exclusiveGroup?: string
  preset?: Record<string, unknown>
}

export interface ModuleDetail {
  moduleId: string
  name: I18n
  description?: string
  instances?: InstanceRule
  expandedInstances: string[]
  properties?: FunctionSpec[]
  telemetry?: FunctionSpec[]
  services?: FunctionSpec[]
  events?: FunctionSpec[]
  fields?: Record<string, FieldDef>
  enums?: Record<string, EnumValue[]>
  origin?: 'standard' | 'custom'
}

export type ThingModelNodeKind = 'module' | 'property' | 'telemetry' | 'service' | 'event'

export interface ThingModelEditInput {
  op: 'rename' | 'add'
  kind: ThingModelNodeKind
  moduleId?: string
  identifier?: string
  name: I18n
  description?: string
  instances?: InstanceRule
  dataType?: string
  unit?: string
  specs?: Specs
  sourceMode?: string
  valueSource?: string
  accessMode?: 'readOnly' | 'readWrite'
  writeMode?: 'desired'
  paramKey?: string
  history?: { mode: number; intervalSeconds?: number }
  callType?: string
  input?: ParamRef[]
  output?: ParamRef[]
  type?: string
  params?: ParamRef[]
}

export interface ThingModelDetail {
  id: string
  name: I18n
  description?: string
  revision: string
  templateId?: string
  functionRefs?: string[]
  productParams: ProductParamDef[]
  actionCard?: { actions: ActionDef[] }
  modules: ModuleDetail[]
}

export interface Product {
  id: number
  code: string
  name: string
  modelId: string
  adapterCode: string
  description: string
  params: Record<string, unknown>
  createdAt: string
}

export interface Device {
  id: number
  productId: number
  productName?: string
  modelId?: string
  adapterCode: string
  online?: boolean | null
  parentId: number | null
  rootId: number
  sn: string
  name: string
  lifecycleState: number
  createdAt: string
}

export interface TelemetryValue {
  moduleInstance: string
  identifier: string
  value: unknown
  observedAt: string
  receivedAt: string
  source?: number
  reporter?: number
}

export interface TelemetryInput {
  moduleInstance: string
  identifier: string
  value: unknown
}

// 历史点：raw 只有 value，降采样带 avg/min/max；t 为毫秒时间戳。
export interface TelemetryHistoryPoint {
  t: number
  source?: number
  reporter?: number
  receivedAt?: string
  value?: unknown
  avg?: number
  min?: number
  max?: number
}

export interface TelemetryHistoryResult {
  moduleInstance: string
  identifier: string
  dataType: string
  unit?: string
  interval: 'raw' | '5m' | '1h' | '1d'
  points: TelemetryHistoryPoint[]
}

// 时间范围必填（总跨度 ≤31 天）；interval 留空由后端按跨度自动选最细粒度。
export interface TelemetryHistoryQuery {
  moduleInstance: string
  identifier: string
  from: string
  to: string
  interval?: 'raw' | '5m' | '1h' | '1d'
}

export interface Adapter {
  code: string
  name: string
  simulation?: boolean
}

export interface DeviceNode extends Device {
  children?: DeviceNode[] | null
}

export type ModelCategory = 'properties' | 'telemetry' | 'services' | 'events'

export interface Capability {
  moduleInstance: string
  identifier: string
  category: ModelCategory | 'device'
  supported: boolean
  allowed: boolean
  reason?: string
}

export interface AttributeValue {
  category?: ModelCategory
  moduleInstance: string
  identifier: string
  name: I18n
  dataType: string
  unit?: string
  value: unknown
  accessMode?: FunctionSpec['accessMode']
  valueSource?: string
  observedAt?: string
  receivedAt?: string
  source?: number
  reporter?: number
}

export interface DesiredValue {
  moduleInstance: string
  identifier: string
  value: unknown
  desiredVersion: number
  syncState: number
  syncReason?: string
  syncedAt?: string
  updatedAt: string
}

export interface Diagnostic {
  requestNo?: string
  correlationId?: string
  rawRequest?: Record<string, unknown>
  rawResponse?: Record<string, unknown>
  rawObservation?: Record<string, unknown>
  sendCount: number
  executionCount: number
  configApplyCount: number
  readbackAt?: string
}

export interface Observation {
  outcome: string
  updated: number
  issues?: {
    moduleInstance?: string
    category?: string
    identifier?: string
    reasonCode: string
  }[]
  diagnostic?: Diagnostic
}

export interface ServiceRequest {
  requestNo: string
  input: Record<string, unknown>
  timeoutMs?: number
}

export interface ServiceCall extends ServiceRequest {
  id: number
  moduleInstance: string
  identifier: string
  adapterCode: string
  correlationId?: string
  status: string
  result?: Record<string, unknown>
  diagnostic?: Diagnostic
  errorCode?: string
  errorMessage?: string
  startedAt: string
  sentAt?: string
  finishedAt?: string
  timedOutAt?: string
  refreshAllowed?: boolean
}

export interface DeviceEvent {
  id: number
  moduleInstance: string
  identifier: string
  eventType: string
  params: Record<string, unknown>
  observedAt: string
  receivedAt?: string
  createTime?: string
  source?: number
  reporter?: number
}

function devicePath(id: number | string) {
  return '/api/v1/devices/' + encodeURIComponent(id)
}

function pointPath(moduleInstance: string, identifier: string) {
  return encodeURIComponent(moduleInstance) + '/' + encodeURIComponent(identifier)
}

export const iotApi = {
  listAdapters: () => apiFetch<{ adapters: Adapter[] }>('/api/v1/adapters'),
  listThingModelTemplates: () => apiFetch<{ templates: ModelSummary[] }>('/api/v1/thing-model-templates'),
  getProductThingModel: (productId: number | string) =>
    apiFetch<{ model: ThingModelDetail }>(`/api/v1/products/${productId}/thing-model`),
  editProductThingModel: (productId: number | string, body: ThingModelEditInput) =>
    apiFetch<{ model: ThingModelDetail }>(`/api/v1/products/${productId}/thing-model`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  resetProductThingModel: (productId: number | string) =>
    apiFetch<{ model: ThingModelDetail }>(`/api/v1/products/${productId}/thing-model/reset`, {
      method: 'POST',
    }),

  listProducts: () => apiFetch<{ products: Product[] }>('/api/v1/products'),
  createProduct: (body: {
    code: string
    name: string
    templateId: string
    adapterCode: string
    description?: string
    params?: Record<string, unknown>
  }) => apiFetch<{ product: Product }>('/api/v1/products', { method: 'POST', body: JSON.stringify(body) }),
  updateProduct: (id: number | string, body: { name?: string; description?: string; params?: Record<string, unknown> }) =>
    apiFetch<{ product: Product }>(`/api/v1/products/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  deleteProduct: (id: number | string) =>
    apiFetch<void>(`/api/v1/products/${id}`, { method: 'DELETE' }),

  getDeviceTree: () => apiFetch<{ tree: DeviceNode[] }>('/api/v1/devices/tree'),
  createDevice: (body: { productId: number; name: string; sn: string; parentId?: number | null }) =>
    apiFetch<{ device: Device }>('/api/v1/devices', { method: 'POST', body: JSON.stringify(body) }),
  getDevice: (id: number | string) =>
    apiFetch<{ device: Device; latestTelemetry: TelemetryValue[] }>(devicePath(id)),
  deleteDevice: (id: number | string) =>
    apiFetch<void>(devicePath(id), { method: 'DELETE' }),
  updateDevice: (id: number | string, body: { name?: string; lifecycleState?: number }) =>
    apiFetch<{ device: Device }>(devicePath(id), {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  getAttributes: (id: number | string) =>
    apiFetch<{ attributes: AttributeValue[]; capabilities: Capability[] }>(devicePath(id) + '/attributes'),
  listDesired: (id: number | string) => apiFetch<{ desired: DesiredValue[] }>(devicePath(id) + '/desired'),
  setDesired: (id: number | string, moduleInstance: string, identifier: string, value: unknown, expectedVersion: number) =>
    apiFetch<{ desired: DesiredValue }>(devicePath(id) + '/properties/' + pointPath(moduleInstance, identifier), {
      method: 'PUT',
      body: JSON.stringify({ value, expectedVersion }),
    }),
  syncDesired: (id: number | string) =>
    apiFetch<{ observation: Observation }>(devicePath(id) + '/desired/sync', { method: 'POST' }),
  refreshDevice: (id: number | string) =>
    apiFetch<{ observation: Observation }>(devicePath(id) + '/refresh', { method: 'POST' }),
  simulate: (id: number | string, scenario: string) =>
    apiFetch<{ observation: Observation }>(devicePath(id) + '/simulate', { method: 'POST', body: JSON.stringify({ scenario }) }),
  callService: (id: number | string, moduleInstance: string, identifier: string, body: ServiceRequest) =>
    apiFetch<{ call: ServiceCall }>(devicePath(id) + '/services/' + pointPath(moduleInstance, identifier), {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  listServiceCalls: (id: number | string) =>
    apiFetch<{ calls: ServiceCall[] }>(devicePath(id) + '/service-calls'),
  getServiceCall: (id: number | string, callId: number) =>
    apiFetch<{ call: ServiceCall }>(devicePath(id) + '/service-calls/' + callId),
  refreshServiceCall: (id: number | string, callId: number) =>
    apiFetch<{ call: ServiceCall }>(devicePath(id) + '/service-calls/' + callId + '/refresh', { method: 'POST' }),
  listEvents: (id: number | string, query: { from: string; to: string }) =>
    apiFetch<{ events: DeviceEvent[] }>(devicePath(id) + '/events?' + new URLSearchParams(query)),
  reportTelemetry: (id: number | string, items: TelemetryInput[]) =>
    apiFetch<{ stored: number }>(devicePath(id) + '/telemetry', {
      method: 'POST',
      body: JSON.stringify({ items }),
    }),
  listTelemetryHistory: (id: number | string, query: TelemetryHistoryQuery) => {
    const params = new URLSearchParams({
      moduleInstance: query.moduleInstance,
      identifier: query.identifier,
      from: query.from,
      to: query.to,
    })
    if (query.interval) params.set('interval', query.interval)
    return apiFetch<TelemetryHistoryResult>(
      devicePath(id) + '/telemetry/history?' + params,
    )
  },
}
