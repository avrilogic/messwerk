import * as v from 'valibot';
import { text } from '../schema.js';

export const recordingName = v.object({ name: text('The name', 120) });
