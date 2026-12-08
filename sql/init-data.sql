-- 初始数据 — 手动执行: sqlite3 ~/.aiapi/aiapi.db < sql/init-data.sql
-- 依赖 sqlite.sql 中的表结构，需先执行 DDL

-- 建角色
INSERT OR IGNORE INTO roles (id, code, name) VALUES (1, 'admin', '管理员');
INSERT OR IGNORE INTO roles (id, code, name) VALUES (2, 'user',  '普通用户');

-- 建权限（entity='API', action='*'）
-- admin 角色（id=1）超管特权：value='*' 放行所有接口
INSERT OR IGNORE INTO role_permission (role_id, entity, action, value) VALUES
  (1, 'API', '*', '*');
-- user 角色权限（id=2）按接口路径精确授权
-- 注意：所有 /xxx/self 路由都必须在这里授权（gate_arch_test.go 有门禁校验），
-- 另外「面向普通用户但不带 /self 后缀」的路由（目前只有 /manager/models，菜单「模型列表」在用）
-- 需要人工判断后补上——门禁推导不出这类路由。
INSERT OR IGNORE INTO role_permission (role_id, entity, action, value) VALUES
  (2, 'API', '*', '/manager/self'),
  (2, 'API', '*', '/manager/recharge/records/self'),
  (2, 'API', '*', '/manager/models'),
  (2, 'API', '*', '/manager/apikeys/list/self'),
  (2, 'API', '*', '/manager/apikeys/create/self'),
  (2, 'API', '*', '/manager/apikeys/toggle/self'),
  (2, 'API', '*', '/manager/apikeys/delete/self'),
  (2, 'API', '*', '/manager/apikeys/rename/self'),
  (2, 'API', '*', '/manager/apikeys/budget/self'),
  (2, 'API', '*', '/manager/apikeys/reveal/self'),
  (2, 'API', '*', '/manager/apikeys/models/get/self'),
  (2, 'API', '*', '/manager/apikeys/models/set/self'),
  (2, 'API', '*', '/manager/profile/update/self'),
  (2, 'API', '*', '/manager/profile/password/self'),
  (2, 'API', '*', '/manager/2fa/setup/self'),
  (2, 'API', '*', '/manager/2fa/confirm/self'),
  (2, 'API', '*', '/manager/2fa/disable/self'),
  (2, 'API', '*', '/manager/usage/stats/self'),
  (2, 'API', '*', '/manager/usage/filters/self'),
  (2, 'API', '*', '/manager/files/upload/self'),
  (2, 'API', '*', '/manager/files/list/self'),
  (2, 'API', '*', '/manager/files/delete/self');

-- 建菜单
INSERT OR IGNORE INTO menus (id, parent_id, name, path, sort_order) VALUES
  (1,  0, '使用统计',     '/usage',           1),
  (2,  0, 'API 密钥',     '/apikeys',         2),
  (3,  0, '模型列表',     '/models',          3),
  (4,  0, '充值记录',     '/recharge',        4),
  (5,  0, '仪表盘',       '/admin/dashboard', 5),
  (6,  0, '用户管理',     '/admin/users',     6),
  (7,  0, '提供商管理', '/admin/providers', 7),
  (8,  0, '模型管理',     '/admin/models',    8),
  (9,  0, '全局统计',     '/admin/usage',     9),
  (10, 0, '充值记录',     '/admin/recharge',  10);
INSERT OR IGNORE INTO menus (id, parent_id, name, path, sort_order) VALUES
  (11, 0, '个人设置',     '/profile',          11),
  (12, 0, '接口文档',     '/docs',             12),
  (13, 0, '系统设置',     '/admin/settings',   13);
INSERT OR IGNORE INTO menus (id, parent_id, name, path, sort_order) VALUES
  (14, 0, '图床',         '/files',            10),
  (15, 0, '图床管理',     '/admin/files',      14);

-- 存量库升级（种子是 INSERT OR IGNORE，改名与删除不会自动生效，升级后需手工执行一次）：
--   UPDATE menus SET name='模型管理' WHERE id=8;   -- 原「模型定价」
--   UPDATE menus SET name='充值记录' WHERE id=4;   -- 原「充值中心」
--   DELETE FROM role_permission WHERE role_id=2 AND entity='API' AND value='/manager/recharge/self';

-- 分配菜单给角色
-- admin 角色（id=1）→ 全部菜单
INSERT OR IGNORE INTO role_menus (role_id, menu_id) VALUES
  (1, 1), (1, 2), (1, 3), (1, 4), (1, 5), (1, 6), (1, 7), (1, 8), (1, 9), (1, 10), (1, 11), (1, 12), (1, 13), (1, 14), (1, 15);
-- user 角色（id=2）→ 自助菜单
INSERT OR IGNORE INTO role_menus (role_id, menu_id) VALUES
  (2, 1), (2, 2), (2, 3), (2, 4), (2, 11), (2, 12), (2, 14);

-- 系统配置默认值
INSERT OR IGNORE INTO system_settings (skey, svalue, value_type, description) VALUES
  ('request_log_enabled', 'false', 'bool', '是否记录代理请求日志（request_logs 表）'),
  ('cache_sync_keys', '["request_log_enabled","file_host_enabled","file_host_ttl_hours","file_host_max_size_mb","file_host_user_quota_mb","file_host_public_base_url","file_host_allowed_mimes","proxy_file_enabled"]', 'json', '需要按需定时同步到本地缓存的系统配置 Key 列表'),
  ('file_host_enabled', 'true', 'bool', '是否允许登录用户上传图片到临时图床'),
  ('file_host_ttl_hours', '24', 'int', '图床图片有效期（小时），过期后公开链接立即 404'),
  ('file_host_max_size_mb', '10', 'int', '图床单图大小上限（MB）'),
  ('file_host_user_quota_mb', '1024', 'int', '图床每用户未过期图片的总容量上限（MB），0 为不限制'),
  ('file_host_public_base_url', '', 'string', '图床外链前缀；留空返回相对路径 /i/<token>'),
  ('file_host_allowed_mimes', '["image/png","image/jpeg","image/gif"]', 'json', '图床允许上传的 MIME 列表'),
  ('proxy_file_enabled', 'false', 'bool', '是否启用 /proxy 文件接口（上传、查询、下载、删除）；关闭后全部返回 404');

-- 建管理员账号并分配角色（password 用 bcrypt 生成，替换 <bcrypt-hash>）
-- INSERT INTO users (name, account, password, unlimited, enabled) VALUES ('管理员', 'admin', '<bcrypt-hash>', 1, 1);
-- INSERT INTO user_roles (user_id, role_id) VALUES ((SELECT id FROM users WHERE account='admin'), 1);
