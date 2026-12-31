#!/usr/bin/env node
import { runCli } from './cli/run.js';
import { safeFailure } from './core/common.js';

const args = process.argv.slice(2);
try {
  await runCli(args);
} catch (error) {
  const { code, message } = safeFailure(error);
  process.exitCode = 1;
  if (args.includes('--json')) console.log(JSON.stringify({ error: { code, message } }));
  else console.error(message);
}
