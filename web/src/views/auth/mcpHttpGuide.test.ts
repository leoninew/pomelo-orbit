// @vitest-environment happy-dom
import { afterEach, describe, expect, it } from 'vitest';
import {
  buildMcpHttpClientConfig,
  MCP_PAT_PLACEHOLDER,
  resolveMcpHttpEndpointUrl,
} from './mcpHttpGuide';

describe('mcpHttpGuide', () => {
  afterEach(() => {
    delete window.__CONFIG__;
  });

  it('returns empty string when endpoint path is empty', () => {
    expect(
      resolveMcpHttpEndpointUrl('', 'https://orbit-api.example.com', 'https://ui.example.com')
    ).toBe('');
    expect(resolveMcpHttpEndpointUrl('   ', '', 'https://ui.example.com')).toBe('');
  });

  it('resolves endpoint URLs across empty, absolute, and relative publicUrl forms without double slashes or duplicate /api', () => {
    expect(resolveMcpHttpEndpointUrl('/api/mcp', '', 'http://127.0.0.1:9021/')).toBe(
      'http://127.0.0.1:9021/api/mcp'
    );
    expect(
      resolveMcpHttpEndpointUrl('/api/mcp', 'https://api.example.com/', 'https://ui.example.com')
    ).toBe('https://api.example.com/api/mcp');
    expect(
      resolveMcpHttpEndpointUrl(
        '/api/mcp',
        'https://orbit.example.com/api/',
        'https://ui.example.com'
      )
    ).toBe('https://orbit.example.com/api/mcp');
    expect(
      resolveMcpHttpEndpointUrl(
        '/api/mcp',
        'https://orbit.example.com/sub/',
        'https://ui.example.com'
      )
    ).toBe('https://orbit.example.com/sub/api/mcp');
    expect(
      resolveMcpHttpEndpointUrl(
        '/api/mcp',
        'https://orbit.example.com/sub/api/',
        'https://ui.example.com'
      )
    ).toBe('https://orbit.example.com/sub/api/mcp');
    expect(resolveMcpHttpEndpointUrl('/api/mcp', '/api/', 'https://orbit.example.com')).toBe(
      'https://orbit.example.com/api/mcp'
    );
    expect(resolveMcpHttpEndpointUrl('/api/mcp', '/orbit/', 'https://orbit.example.com')).toBe(
      'https://orbit.example.com/orbit/api/mcp'
    );
    expect(resolveMcpHttpEndpointUrl('/api/mcp', '/orbit/myapi', 'https://orbit.example.com')).toBe(
      'https://orbit.example.com/orbit/myapi/api/mcp'
    );
    expect(resolveMcpHttpEndpointUrl('/api/mcp', '/', 'https://orbit.example.com')).toBe(
      'https://orbit.example.com/api/mcp'
    );
  });

  it('builds a Streamable HTTP client config using only the PAT placeholder', () => {
    const endpointUrl = 'https://orbit.example.com/api/mcp';
    const snippet = buildMcpHttpClientConfig(endpointUrl);
    const parsed = JSON.parse(snippet) as {
      mcpServers: { 'pomelo-orbit': { url: string; headers: { Authorization: string } } };
    };
    expect(parsed.mcpServers['pomelo-orbit']).toEqual({
      url: endpointUrl,
      headers: {
        Authorization: `Bearer ${MCP_PAT_PLACEHOLDER}`,
      },
    });
  });

  it('defaults to runtime publicUrl and current window origin', () => {
    window.__CONFIG__ = { publicUrl: 'https://api-runtime.example.com/' };
    expect(resolveMcpHttpEndpointUrl('/api/mcp')).toBe('https://api-runtime.example.com/api/mcp');
  });
});
