// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { ref, onMounted, onUnmounted } from "vue";

export function useMediaQuery(query) {
    const list = window.matchMedia(query);
    const matches = ref(list.matches);

    function update(event) {
        matches.value = event.matches;
    }

    onMounted(() => {
        matches.value = list.matches;
        list.addEventListener("change", update);
    });

    onUnmounted(() => {
        list.removeEventListener("change", update);
    });

    return matches;
}
