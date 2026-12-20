import { timestampDate, type Timestamp } from '@bufbuild/protobuf/wkt';

const dateTime = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });

/** A point in time in the reader's zone; empty if there is none. */
export function when(t: Timestamp | undefined): string {
	return t ? dateTime.format(timestampDate(t)) : '';
}
