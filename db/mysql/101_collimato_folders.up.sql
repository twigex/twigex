CREATE TABLE IF NOT EXISTS `collimato_folders` (
  `id` varchar(36) NOT NULL,
  `workspace_id` varchar(36) NOT NULL,
  `parent_id` varchar(36) NOT NULL DEFAULT '',
  `name` varchar(100) NOT NULL,
  `created_by` varchar(36) NOT NULL,
  `created_at` bigint NOT NULL,
  `updated_at` bigint NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `collimato_folder_name` (`workspace_id`, `parent_id`, `name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
