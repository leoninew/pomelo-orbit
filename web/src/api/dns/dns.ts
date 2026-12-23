import type {
  DNSConfigResp,
  ManagedDomainListResp,
  ManagedDomainResp,
  RecordCreateReq,
  RecordPaginatedResp,
  RecordResp,
  RecordUpdateReq,
  ZoneListResp,
} from '@/gen/proto/orbit/v1/dns/dns';
import request from '@/utils/request';

function requestConfig(params: Record<string, unknown>, signal?: AbortSignal) {
  return signal ? { params, signal } : { params };
}

export const dnsApi = {
  getConfig(projectId: string, signal?: AbortSignal): Promise<DNSConfigResp> {
    return request.get('/api/dns/config', requestConfig({ project_id: projectId }, signal));
  },

  updateToken(projectId: string, apiToken: string, signal?: AbortSignal): Promise<DNSConfigResp> {
    return request.put(
      '/api/dns/config',
      { api_token: apiToken },
      requestConfig({ project_id: projectId }, signal)
    );
  },

  clearToken(projectId: string, signal?: AbortSignal): Promise<DNSConfigResp> {
    return request.delete('/api/dns/config', requestConfig({ project_id: projectId }, signal));
  },

  zones(projectId: string, signal?: AbortSignal): Promise<ZoneListResp> {
    return request.get('/api/dns/zone', requestConfig({ project_id: projectId }, signal));
  },

  domains(projectId: string, signal?: AbortSignal): Promise<ManagedDomainListResp> {
    return request.get('/api/dns/domain', requestConfig({ project_id: projectId }, signal));
  },

  setDomainEnabled(
    projectId: string,
    zoneId: string,
    enabled: boolean,
    signal?: AbortSignal
  ): Promise<ManagedDomainResp> {
    return request.put(
      `/api/dns/domain/${encodeURIComponent(zoneId)}`,
      { enabled },
      requestConfig({ project_id: projectId }, signal)
    );
  },

  records(
    projectId: string,
    zoneId: string,
    types: readonly string[],
    page: number,
    perPage: number,
    search: string,
    signal?: AbortSignal
  ): Promise<RecordPaginatedResp> {
    const type = types
      .map((item) => item.trim())
      .filter(Boolean)
      .join(',');
    return request.get(
      `/api/dns/zone/${encodeURIComponent(zoneId)}/record`,
      requestConfig(
        {
          project_id: projectId,
          type: type || undefined,
          page,
          per_page: perPage,
          search: search || undefined,
        },
        signal
      )
    );
  },

  create(
    projectId: string,
    zoneId: string,
    data: RecordCreateReq,
    signal?: AbortSignal
  ): Promise<RecordResp> {
    return request.post(
      `/api/dns/zone/${encodeURIComponent(zoneId)}/record`,
      data,
      requestConfig({ project_id: projectId }, signal)
    );
  },

  delete(projectId: string, zoneId: string, recordId: string, signal?: AbortSignal): Promise<void> {
    return request.delete(
      `/api/dns/zone/${encodeURIComponent(zoneId)}/record/${encodeURIComponent(recordId)}`,
      requestConfig({ project_id: projectId }, signal)
    );
  },

  update(
    projectId: string,
    zoneId: string,
    recordId: string,
    data: RecordUpdateReq,
    signal?: AbortSignal
  ): Promise<RecordResp> {
    return request.put(
      `/api/dns/zone/${encodeURIComponent(zoneId)}/record/${encodeURIComponent(recordId)}`,
      data,
      requestConfig({ project_id: projectId }, signal)
    );
  },
};
