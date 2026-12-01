// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { t } from "@/i18n";

export function useAgentToolLabels() {
    function agentToolLabel(toolName) {
        const key = `agents.tools.${toolName}`;
        const label = t.value(key);

        if (label === key) {
            return toolName;
        }

        return label;
    }

    return { agentToolLabel };
}
