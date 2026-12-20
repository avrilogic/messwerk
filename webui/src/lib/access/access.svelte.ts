import type { GetAccessResponse } from '../gen/messwerk/v1/access_pb.js';

/** What this browser may do on the bench. The layout loads it. */
class Access {
	loaded = $state(false);
	passwordSet = $state(false);
	/** Without it this browser may only watch. */
	mayOperate = $state(false);
	/** The devices are simulated. */
	demo = $state(false);
	/** The dialog for the password is open. */
	asking = $state(false);

	set(a: GetAccessResponse) {
		this.loaded = true;
		this.passwordSet = a.passwordSet;
		this.mayOperate = a.mayOperate;
		this.demo = a.demo;
	}

	/** The server wants the password. */
	refused() {
		this.passwordSet = true;
		this.mayOperate = false;
		this.asking = true;
	}
}

export const access = new Access();
