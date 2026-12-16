UPDATE "pipeline_stage"
SET "script" = 'set -e
# 将目录所有权改为当前执行用户
chown -R $(id -u):$(id -g) /workspace
# 清理上次异常中断残留的 Git 锁文件
if [ -d /workspace/.git ]; then
  find /workspace/.git -type f -name ''*.lock'' -exec rm -f {} +
fi

# 强制全局关闭 SSL 验证
git config --global http.sslVerify "false"
git config --system http.sslVerify "false"
# 信任工作区目录
git config --global --add safe.directory /workspace
# 初始化仓库
git init
git remote remove origin 2>/dev/null || true
git remote add origin {{ repository_url }}
# 拉取代码
git fetch --depth=1 --force origin {{ repository_ref }}
git clean -fd
git checkout --force -B {{ repository_ref }} FETCH_HEAD',
    "version" = CASE WHEN "version" = 2 THEN 3 ELSE "version" END
WHERE "id" = '01M38WMQDCY38G5B09PD7JG1YW'
  AND "kind" = 'template'
  AND "script" = 'set -e
# 将目录所有权改为当前执行用户
chown -R $(id -u):$(id -g) /workspace

# 强制全局关闭 SSL 验证
git config --global http.sslVerify "false"
git config --system http.sslVerify "false"
# 信任工作区目录
git config --global --add safe.directory /workspace
# 初始化仓库
git init
git remote remove origin 2>/dev/null || true
git remote add origin {{ repository_url }}
# 拉取代码
git fetch --depth=1 --force origin {{ repository_ref }}
git clean -fd
git checkout --force -B {{ repository_ref }} FETCH_HEAD';

UPDATE "pipeline_stage_reference"
SET "script" = 'set -e
# 将目录所有权改为当前执行用户
chown -R $(id -u):$(id -g) /workspace
# 清理上次异常中断残留的 Git 锁文件
if [ -d /workspace/.git ]; then
  find /workspace/.git -type f -name ''*.lock'' -exec rm -f {} +
fi

# 强制全局关闭 SSL 验证
git config --global http.sslVerify "false"
git config --system http.sslVerify "false"
# 信任工作区目录
git config --global --add safe.directory /workspace
# 初始化仓库
git init
git remote remove origin 2>/dev/null || true
git remote add origin {{ repository_url }}
# 拉取代码
git fetch --depth=1 --force origin {{ repository_ref }}
git clean -fd
git checkout --force -B {{ repository_ref }} FETCH_HEAD',
    "source_template_stage_version" = CASE WHEN "source_template_stage_version" = 2 THEN 3 ELSE "source_template_stage_version" END
WHERE "source_template_stage_id" = '01M38WMQDCY38G5B09PD7JG1YW'
  AND "script" = 'set -e
# 将目录所有权改为当前执行用户
chown -R $(id -u):$(id -g) /workspace

# 强制全局关闭 SSL 验证
git config --global http.sslVerify "false"
git config --system http.sslVerify "false"
# 信任工作区目录
git config --global --add safe.directory /workspace
# 初始化仓库
git init
git remote remove origin 2>/dev/null || true
git remote add origin {{ repository_url }}
# 拉取代码
git fetch --depth=1 --force origin {{ repository_ref }}
git clean -fd
git checkout --force -B {{ repository_ref }} FETCH_HEAD';

UPDATE "pipeline_stage"
SET "script" = 'set -e
# 将目录所有权改为当前执行用户
chown -R $(id -u):$(id -g) /workspace
# 清理上次异常中断残留的 Git 锁文件
if [ -d /workspace/.git ]; then
  find /workspace/.git -type f -name ''*.lock'' -exec rm -f {} +
fi

# 强制全局关闭 SSL 验证
git config --global http.sslVerify "false"
git config --system http.sslVerify "false"
# 信任工作区目录
git config --global --add safe.directory /workspace
# 初始化仓库
git init
git remote remove origin 2>/dev/null || true
git remote add origin {{ repository_url }}
# 拉取代码
git fetch --depth=1 --force origin {{ repository_ref }}
git clean -fd
git checkout --force -B {{ repository_ref }} FETCH_HEAD',
    "source_template_stage_version" = CASE WHEN "source_template_stage_version" = 2 THEN 3 ELSE "source_template_stage_version" END
WHERE "kind" = 'application'
  AND "source_template_stage_id" = '01M38WMQDCY38G5B09PD7JG1YW'
  AND "script" = 'set -e
# 将目录所有权改为当前执行用户
chown -R $(id -u):$(id -g) /workspace

# 强制全局关闭 SSL 验证
git config --global http.sslVerify "false"
git config --system http.sslVerify "false"
# 信任工作区目录
git config --global --add safe.directory /workspace
# 初始化仓库
git init
git remote remove origin 2>/dev/null || true
git remote add origin {{ repository_url }}
# 拉取代码
git fetch --depth=1 --force origin {{ repository_ref }}
git clean -fd
git checkout --force -B {{ repository_ref }} FETCH_HEAD';
