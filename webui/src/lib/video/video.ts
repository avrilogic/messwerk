// What the video pages share. Pure: no Svelte in here.
import { durationMs, type Duration } from '@bufbuild/protobuf/wkt';
import { VideoChanges, VideoEnd, VideoRecordingState, type VideoSetup } from '../gen/messwerk/v1/video_pb.js';

export const recordingStates: Record<VideoRecordingState, { label: string; ink: string }> = {
	[VideoRecordingState.UNSPECIFIED]: { label: 'Unknown', ink: '' },
	[VideoRecordingState.RUNNING]: { label: 'Recording', ink: 'text-stop' },
	[VideoRecordingState.FINISHED]: { label: 'Finished', ink: 'text-muted-foreground' },
	[VideoRecordingState.INTERRUPTED]: { label: 'Interrupted', ink: 'text-warning' }
};

/** Why a recording ended, as a sentence; empty if nobody wonders. */
export const ends: Partial<Record<VideoEnd, string>> = {
	[VideoEnd.STILL]: 'It stopped by itself, because the picture did not change any more.',
	[VideoEnd.LONGEST]: 'It stopped by itself after the longest time that was set.',
	[VideoEnd.DISK_FULL]: 'It stopped because the disk was almost full.',
	[VideoEnd.GONE]: 'It stopped because no picture arrived any more.',
	[VideoEnd.FAILED]: 'It stopped because the file could not be written. The server’s log says why.'
};

export const changes = [
	{ value: VideoChanges.SMALL, label: 'Small', title: 'Small ones too, like a hand in a corner' },
	{ value: VideoChanges.NORMAL, label: 'Normal', title: 'What moves in an ordinary scene, not the noise of a tape' },
	{ value: VideoChanges.LARGE, label: 'Large', title: 'Only large ones, for a picture that is very noisy' }
];

/** How wide a picture is shown for its height. */
export function shapeOf(s: Pick<VideoSetup, 'shape' | 'width' | 'height'>): number {
	const [w, h] = s.shape.split(':').map(Number);
	if (w && h) return w / h;
	return s.width && s.height ? s.width / s.height : 4 / 3;
}

/** "30 s", "2 min", "1 h 30 min". */
export function span(seconds: number): string {
	if (!seconds) return 'Never';
	if (seconds < 60) return `${seconds} s`;
	const [h, m] = [Math.floor(seconds / 3600), Math.round((seconds % 3600) / 60)];
	return [h && `${h} h`, m && `${m} min`].filter(Boolean).join(' ');
}

/** The choices of a list and the present value, if it is another one. */
export const withValue = (list: number[], value: number) =>
	list.includes(value) ? list : [...list, value].sort((a, b) => a - b);

/** How long the disk lasts at the present speed; empty while nobody can know, or if it is more than a day. */
export function lasts(free: number, size: number, seconds: number): string {
	const left = (free * seconds) / size;
	if (seconds < 30 || !(left < 86_400)) return '';
	return left < 600 ? span(Math.round(left)) : span(Math.round(left / 600) * 600);
}

/** How many pictures a second, without needless digits. */
export const rateText = (rate: number) => `${Number(rate.toFixed(2))}`;

/** A time of the server in seconds; 0 without one. */
export const seconds = (d: Duration | undefined) => (d ? durationMs(d) / 1000 : 0);
