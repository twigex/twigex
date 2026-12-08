// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";

const routerPush = vi.fn();

vi.mock("vue-router", () => ({
    useRoute: () => ({ params: { threadId: "thread-a" } }),
    useRouter: () => ({ push: routerPush }),
}));

vi.mock("@/js/websocket", () => ({
    onReconnect: () => () => {},
}));

const renameThread = vi.fn();
const deleteThread = vi.fn();
const archiveThread = vi.fn();
const summarizeThread = vi.fn();
const unarchiveThread = vi.fn();
const getArchivedThreads = vi.fn();

vi.mock("@/services/agentService", () => ({
    default: {
        getThreads: async () => ({ data: [] }),
        renameThread: (...args) => renameThread(...args),
        deleteThread: (...args) => deleteThread(...args),
        archiveThread: (...args) => archiveThread(...args),
        summarizeThread: (...args) => summarizeThread(...args),
        unarchiveThread: (...args) => unarchiveThread(...args),
        getArchivedThreads: (...args) => getArchivedThreads(...args),
    },
}));

import ChatNavigationAgents from "@/components/Chat/Navigation/ChatNavigationAgents.vue";
import { useAgentsStore } from "@/store/agents";

globalThis.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

async function showThreads(threads) {
    const store = useAgentsStore();

    store.threads = threads;
    store.threadsLoaded = true;

    if (!getArchivedThreads.getMockImplementation()) {
        getArchivedThreads.mockResolvedValue({ data: [] });
    }

    const wrapper = mount(ChatNavigationAgents, { attachTo: document.body });

    await flushPromises();

    return { store, wrapper };
}

function buttonWithText(text) {
    return [...document.querySelectorAll("button")].find((button) => {
        return button.textContent.trim() === text;
    });
}

async function chooseFromMenu(wrapper, itemText) {
    await wrapper.find("button[aria-haspopup]").trigger("click");
    await flushPromises();

    buttonWithText(itemText).click();
    await flushPromises();
}

describe("ChatNavigationAgents", () => {
    let wrapper;

    beforeEach(() => {
        setActivePinia(createPinia());
        routerPush.mockClear();
        renameThread.mockReset();
        deleteThread.mockReset();
        archiveThread.mockReset();
        summarizeThread.mockReset();
        unarchiveThread.mockReset();
        getArchivedThreads.mockReset();
    });

    afterEach(() => {
        wrapper?.unmount();
        document.body.innerHTML = "";
    });

    it("renames a conversation from its menu", async () => {
        const shown = await showThreads([
            { id: "thread-a", title: "Hello", reply_status: "ready" },
        ]);

        wrapper = shown.wrapper;
        renameThread.mockResolvedValue({ data: { id: "thread-a", title: "Weekly report" } });

        await chooseFromMenu(wrapper, "Rename");

        const input = document.querySelector("#agent-thread-title");

        input.value = "  Weekly report  ";
        input.dispatchEvent(new Event("input"));
        await flushPromises();

        buttonWithText("Save").click();
        await flushPromises();

        expect(renameThread).toHaveBeenCalledWith("thread-a", "Weekly report");
        expect(shown.store.threads[0].title).toBe("Weekly report");
    });

    it("deletes the open conversation and goes back to a new one", async () => {
        const shown = await showThreads([
            { id: "thread-a", title: "Hello", reply_status: "ready" },
        ]);

        wrapper = shown.wrapper;
        deleteThread.mockResolvedValue({});

        await chooseFromMenu(wrapper, "Delete");

        buttonWithText("Delete").click();
        await flushPromises();

        expect(deleteThread).toHaveBeenCalledWith("thread-a");
        expect(shown.store.threads).toEqual([]);
        expect(routerPush).toHaveBeenCalledWith({ name: "chat-agents" });
    });

    it("does not offer to delete a conversation the agent is writing in", async () => {
        const shown = await showThreads([
            { id: "thread-a", title: "Hello", reply_status: "writing" },
        ]);

        wrapper = shown.wrapper;

        await wrapper.find("button[aria-haspopup]").trigger("click");
        await flushPromises();

        expect(buttonWithText("Rename")).toBeDefined();
        expect(buttonWithText("Summarize conversation")).toBeUndefined();
        expect(buttonWithText("Archive")).toBeUndefined();
        expect(buttonWithText("Delete")).toBeUndefined();
    });

    it("summarizes a conversation from its menu and shows it as being written", async () => {
        const shown = await showThreads([
            { id: "thread-a", title: "Hello", reply_status: "ready", archived_at: 0 },
        ]);

        wrapper = shown.wrapper;
        summarizeThread.mockResolvedValue({});

        await chooseFromMenu(wrapper, "Summarize conversation");

        expect(summarizeThread).toHaveBeenCalledWith("thread-a");
        expect(shown.store.threads[0].reply_status).toBe("writing");
    });

    it("does not offer to summarize while an action waits for a decision", async () => {
        const shown = await showThreads([
            { id: "thread-a", title: "Hello", reply_status: "needs_approval" },
        ]);

        wrapper = shown.wrapper;

        await wrapper.find("button[aria-haspopup]").trigger("click");
        await flushPromises();

        expect(buttonWithText("Summarize conversation")).toBeUndefined();
        expect(buttonWithText("Archive")).toBeDefined();
    });

    it("archives a conversation from its menu", async () => {
        const shown = await showThreads([
            { id: "thread-a", title: "Hello", reply_status: "ready", archived_at: 0 },
        ]);

        wrapper = shown.wrapper;
        archiveThread.mockResolvedValue({
            data: { id: "thread-a", title: "Hello", reply_status: "ready", archived_at: 400 },
        });

        await chooseFromMenu(wrapper, "Archive");

        expect(archiveThread).toHaveBeenCalledWith("thread-a");
        expect(routerPush).not.toHaveBeenCalled();
        expect(shown.store.threads).toEqual([]);
        expect(shown.store.archivedThreads.map((thread) => thread.id)).toEqual(["thread-a"]);
    });

    it("lists archived conversations under Archived and unarchives from there", async () => {
        getArchivedThreads.mockResolvedValue({
            data: [{ id: "thread-b", title: "Old plan", reply_status: "ready", archived_at: 400 }],
        });
        unarchiveThread.mockResolvedValue({
            data: { id: "thread-b", title: "Old plan", reply_status: "ready", archived_at: 0 },
        });

        const shown = await showThreads([]);

        wrapper = shown.wrapper;

        const archivedHeading = wrapper.findAll("[aria-expanded]").find((element) => {
            return element.text() === "Archived conversations";
        });

        await archivedHeading.trigger("click");
        await flushPromises();

        expect(getArchivedThreads).toHaveBeenCalledTimes(1);
        expect(wrapper.text()).toContain("Old plan");

        await chooseFromMenu(wrapper, "Unarchive");

        expect(unarchiveThread).toHaveBeenCalledWith("thread-b");
        expect(shown.store.threads.map((thread) => thread.id)).toEqual(["thread-b"]);
        expect(shown.store.archivedThreads).toEqual([]);
    });

    it("hides the archive while nothing is archived", async () => {
        const shown = await showThreads([
            { id: "thread-a", title: "Hello", reply_status: "ready", archived_at: 0 },
        ]);

        wrapper = shown.wrapper;

        expect(wrapper.text()).not.toContain("Archived conversations");
    });

    it("keeps the section open when Enter is pressed on its manage button", async () => {
        const shown = await showThreads([
            { id: "thread-a", title: "Hello", reply_status: "ready", archived_at: 0 },
        ]);

        wrapper = shown.wrapper;

        await wrapper
            .find('button[aria-label="Manage agents"]')
            .trigger("keydown", { key: "Enter" });
        await flushPromises();

        expect(wrapper.text()).toContain("Hello");
        expect(wrapper.find('button[aria-label="Manage agents"]').exists()).toBe(true);
    });
});
