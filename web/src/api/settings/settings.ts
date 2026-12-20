import type {
  SystemConfigResp,
  SystemConfigUpdateReq,
} from '@/gen/proto/orbit/v1/settings/settings';
import request from '@/utils/request';

export const settingApi = {
  getConfig(signal?: AbortSignal): Promise<SystemConfigResp> {
    return signal
      ? request.get('/api/setting/config', { signal })
      : request.get('/api/setting/config');
  },

  updateConfig(data: SystemConfigUpdateReq, signal?: AbortSignal): Promise<SystemConfigResp> {
    return signal
      ? request.put('/api/setting/config', data, { signal })
      : request.put('/api/setting/config', data);
  },
};
