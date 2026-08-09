// Lifecycle for a single backend stream session (logs, exec, port-forward,
// assistant). Every streaming view followed the same fragile recipe by hand:
// open a session, but drop it if the component unmounted or a newer start
// superseded it before the open resolved; subscribe to the `:out`/`:end`
// topics; AckSubscribed only after the listeners are attached so no buffered
// output is lost; and on teardown StopStream + unsubscribe in the right order.
// Getting any step wrong leaks a backend session or races a stale stream over a
// live one, so it lives here once.
import { StopStream, AckSubscribed } from "../../wailsjs/go/main/App";
import { EventsOn } from "../../wailsjs/runtime/runtime";

export function createStream() {
    // The live session id, reactive so templates can gate UI on it.
    let id = $state("");
    // Monotonic token: bumped on every teardown so a start that resolves after
    // it can tell it was superseded.
    let seq = 0;
    // Set on permanent teardown; a start resolving afterwards must not attach.
    let destroyed = false;
    /** @type {Array<() => void>} */
    let unsubs = [];

    function dropSubs() {
        unsubs.forEach((u) => u && u());
        unsubs = [];
    }

    /** Tear down the live session: StopStream + unsubscribe, and bump the token. */
    function stop() {
        seq += 1;
        if (id) {
            StopStream(id);
            id = "";
        }
        dropSubs();
    }

    return {
        /** The live session id, or "" when none. Reactive. */
        get id() {
            return id;
        },

        /**
         * Open a session and wire up its event listeners. `open` resolves the
         * backend session id; `events` maps a topic prefix (e.g. "logs:out") to
         * its handler. If the component is destroyed or a newer start supersedes
         * this one before `open` resolves, the freshly opened session is stopped
         * and no listeners are attached.
         *
         * @param {() => Promise<string>} open
         * @param {Record<string, (data: any) => void>} events
         * @returns {Promise<string|null>} the session id, or null if superseded
         */
        async start(open, events) {
            stop();
            const mySeq = seq;
            const sid = await open();
            if (destroyed || mySeq !== seq) {
                StopStream(sid);
                return null;
            }
            id = sid;
            for (const [topic, handler] of Object.entries(events)) {
                unsubs.push(EventsOn(`${topic}:${sid}`, handler));
            }
            // Listeners are attached: release any output the backend buffered.
            AckSubscribed(sid);
            return sid;
        },

        stop,

        /**
         * Mark a session the server already closed (an `:end` event) as gone,
         * without re-issuing StopStream for a stream that has already ended.
         */
        ended() {
            id = "";
            dropSubs();
        },

        /** Permanent teardown on unmount. */
        destroy() {
            destroyed = true;
            stop();
        },
    };
}
