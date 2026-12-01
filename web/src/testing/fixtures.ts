import type { Resource } from '@/types/resource'

// sample services for the tests: the panel reads the real ones from the server
export const initialResources: Resource[] = [
  { id: 'web', name: 'northstar-web', kind: 'app', status: 'running', project: 'Northstar', domain: 'northstar.io', source: 'github.com/northstar/web', port: '3000' },
  { id: 'api', name: 'northstar-api', kind: 'app', status: 'running', project: 'Northstar', domain: 'api.northstar.io', source: 'github.com/northstar/api', port: '8080' },
  { id: 'docs', name: 'docs-website', kind: 'app', status: 'stopped', project: 'Documentation', domain: 'docs.northstar.io', source: 'github.com/northstar/docs', port: '4321' },
  { id: 'pg', name: 'postgres-main', kind: 'database', status: 'running', project: 'Northstar', domain: 'internal', source: 'postgres:16', port: '5432' },
  { id: 'wp', name: 'wp-corporate', kind: 'app', sourceType: 'template', status: 'running', project: 'Sites', domain: 'corporate.northstar.io', source: 'WordPress 6.9 · template', port: '80' },
  { id: 'redis', name: 'redis-cache', kind: 'cache', status: 'running', project: 'Northstar', domain: 'internal', source: 'redis:7', port: '6379' },
]
