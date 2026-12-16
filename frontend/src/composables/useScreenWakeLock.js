// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { watch, onUnmounted } from "vue";

export function useScreenWakeLock(enabled) {
    let lock = null;

    async function request() {
        if (!navigator.wakeLock || lock || document.visibilityState !== "visible") {
            return;
        }

        try {
            lock = await navigator.wakeLock.request("screen");
            lock.addEventListener("release", () => {
                lock = null;
            });
        } catch {
            lock = null;
        }
    }

    function release() {
        lock?.release();
        lock = null;
    }

    // The browser drops the lock whenever the page is hidden, so take it again on return.
    function onVisibilityChange() {
        if (enabled.value) {
            request();
        }
    }

    watch(
        enabled,
        (on) => {
            if (on) {
                request();
            } else {
                release();
            }
        },
        { immediate: true },
    );

    document.addEventListener("visibilitychange", onVisibilityChange);

    onUnmounted(() => {
        document.removeEventListener("visibilitychange", onVisibilityChange);
        release();
    });
}
