CREATE TABLE IF NOT EXISTS `collimato_twigex_data_grants` (
  `workspace_id` varchar(36) NOT NULL,
  `granted_by` varchar(36) NOT NULL,
  `granted_at` bigint NOT NULL,
  PRIMARY KEY (`workspace_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
