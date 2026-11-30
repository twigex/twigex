CREATE TABLE IF NOT EXISTS `agents` (
  `id` varchar(36) NOT NULL,
  `name` varchar(255) NOT NULL,
  `instructions` text DEFAULT NULL,
  `provider_id` varchar(64) NOT NULL,
  `model` varchar(255) NOT NULL,
  `tool_overrides` json DEFAULT NULL,
  `is_system` tinyint(1) NOT NULL DEFAULT 0,
  `max_steps` int NOT NULL DEFAULT 0,
  `max_tokens` int NOT NULL DEFAULT 0,
  `timeout_seconds` int NOT NULL DEFAULT 0,
  `created_by` varchar(36) NOT NULL,
  `created_at` bigint NOT NULL,
  `updated_at` bigint NOT NULL,
  `deleted_at` bigint NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  KEY `idx_agents_created_by` (`created_by`, `deleted_at`),
  KEY `idx_agents_is_system` (`is_system`, `deleted_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS `agent_threads` (
  `id` varchar(36) NOT NULL,
  `agent_id` varchar(36) NOT NULL,
  `user_id` varchar(36) NOT NULL,
  `title` varchar(255) NOT NULL,
  `reply_status` varchar(16) NOT NULL,
  `failure_reason` varchar(32) NOT NULL DEFAULT '',
  `created_at` bigint NOT NULL,
  `updated_at` bigint NOT NULL,
  `archived_at` bigint NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  KEY `idx_agent_threads_user_archived_updated` (`user_id`, `archived_at`, `updated_at`),
  KEY `idx_agent_threads_reply_status` (`reply_status`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS `agent_messages` (
  `id` varchar(36) NOT NULL,
  `thread_id` varchar(36) NOT NULL,
  `position` int NOT NULL,
  `role` varchar(16) NOT NULL,
  `text` longtext DEFAULT NULL,
  `tool_calls` json DEFAULT NULL,
  `tool_call_id` varchar(255) DEFAULT NULL,
  `is_error` tinyint(1) NOT NULL DEFAULT 0,
  `input_tokens` bigint NOT NULL DEFAULT 0,
  `output_tokens` bigint NOT NULL DEFAULT 0,
  `created_at` bigint NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uniq_agent_messages_thread_position` (`thread_id`, `position`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
