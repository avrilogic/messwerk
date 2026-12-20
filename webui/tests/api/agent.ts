import { expect, inject } from 'vitest';

type Content = { type: 'text'; text: string } | { type: 'image'; data: string; mimeType: string };
export type Answer = { error: string; data: any; image?: { type: string; bytes: Buffer } };

/** An agent as it speaks to the bench: every request stands for itself. */
export class Agent {
	constructor(private password = '') {}

	async request(method: string, params: object = {}): Promise<Response> {
		return fetch(inject('url') + '/mcp', {
			method: 'POST',
			headers: {
				'Content-Type': 'application/json',
				Accept: 'application/json, text/event-stream',
				'MCP-Protocol-Version': '2025-06-18',
				...(this.password && { Authorization: `Bearer ${this.password}` })
			},
			body: JSON.stringify({ jsonrpc: '2.0', id: 1, method, params })
		});
	}

	async ask(method: string, params: object = {}): Promise<any> {
		const res = await this.request(method, params);
		const body = await res.text();
		expect(res.status, body).toBe(200);
		const data = body
			.split('\n')
			.filter((line) => line.startsWith('data: {'))
			.map((line) => JSON.parse(line.slice(6)))
			.find((m) => m.id === 1);
		expect(data?.error, body).toBeUndefined();
		return data.result;
	}

	async use(name: string, args: object = {}): Promise<Answer> {
		const result = await this.ask('tools/call', { name, arguments: args });
		const answer: Answer = { error: '', data: undefined };
		for (const c of result.content as Content[]) {
			if (c.type === 'image') answer.image = { type: c.mimeType, bytes: Buffer.from(c.data, 'base64') };
			else if (result.isError) answer.error = c.text;
			else answer.data = JSON.parse(c.text);
		}
		return answer;
	}
}
