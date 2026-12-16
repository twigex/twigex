// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, it, expect, beforeEach } from "vitest";
import { setActivePinia, createPinia } from "pinia";
import useChatOperations from "@/composables/chat/useChatOperations";
import { useUserStore } from "@/store/user";

let userStore;
let getDirectChannelName;

const directChannel = {
    channel_members: [{ user_id: "user-anna" }, { user_id: "user-daniel" }],
};

beforeEach(() => {
    setActivePinia(createPinia());

    userStore = useUserStore();
    userStore.user = { id: "user-anna", name: "Anna", lastname: "Admin" };

    getDirectChannelName = useChatOperations().getDirectChannelName;
});

function knowDaniel(fields) {
    userStore.usersMap["user-daniel"] = { id: "user-daniel", ...fields };
}

describe("getDirectChannelName", () => {
    it("names the other person by their full name", () => {
        knowDaniel({ name: "Daniel", lastname: "Novak", email: "daniel@example.com" });

        expect(getDirectChannelName(userStore, directChannel)).toBe("Daniel Novak");
    });

    it("falls back to the username, then the email, when there is no name", () => {
        knowDaniel({ name: "", lastname: "", username: "daniel", email: "daniel@example.com" });

        expect(getDirectChannelName(userStore, directChannel)).toBe("daniel");

        knowDaniel({ email: "daniel@example.com" });

        expect(getDirectChannelName(userStore, directChannel)).toBe("daniel@example.com");
    });

    it("stays empty until the other person is loaded", () => {
        expect(getDirectChannelName(userStore, directChannel)).toBe("");
    });
});
