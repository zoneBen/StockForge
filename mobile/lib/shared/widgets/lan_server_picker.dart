import 'package:flutter/material.dart';

import '../../core/network/lan_discovery.dart';

/// Opens a bottom sheet that scans the LAN and returns the selected URL.
///
/// Manual entry is intentionally outside this sheet so WAN and port-forwarded
/// deployments keep working exactly as before.
Future<String?> showLanServerPicker(BuildContext context) {
  return showModalBottomSheet<String>(
    context: context,
    showDragHandle: true,
    isScrollControlled: true,
    builder: (sheetContext) => const _LanServerSheet(),
  );
}

class _LanServerSheet extends StatefulWidget {
  const _LanServerSheet();

  @override
  State<_LanServerSheet> createState() => _LanServerSheetState();
}

class _LanServerSheetState extends State<_LanServerSheet> {
  bool _scanning = true;
  List<DiscoveredServer> _servers = const <DiscoveredServer>[];

  @override
  void initState() {
    super.initState();
    _scan();
  }

  Future<void> _scan() async {
    setState(() {
      _scanning = true;
      _servers = const <DiscoveredServer>[];
    });
    final servers = await LanDiscovery.scan();
    if (!mounted) return;
    setState(() {
      _scanning = false;
      _servers = servers;
    });
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final scheme = theme.colorScheme;
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(20, 4, 20, 20),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(Icons.wifi_find_outlined, color: scheme.primary),
                const SizedBox(width: 10),
                Expanded(
                  child: Text('扫描局域网', style: theme.textTheme.titleMedium),
                ),
                IconButton(
                  tooltip: '重新扫描',
                  onPressed: _scanning ? null : _scan,
                  icon: const Icon(Icons.refresh),
                ),
              ],
            ),
            const SizedBox(height: 4),
            Text(
              '同一局域网内会自动发现 StockForge 服务端；外网或端口转发请手动填写地址。',
              style: theme.textTheme.bodySmall?.copyWith(
                color: scheme.onSurfaceVariant,
                height: 1.45,
              ),
            ),
            const SizedBox(height: 14),
            if (_scanning) ...[
              const LinearProgressIndicator(),
              const SizedBox(height: 12),
              Text(
                '正在广播探测…',
                style: theme.textTheme.bodySmall?.copyWith(
                  color: scheme.onSurfaceVariant,
                ),
              ),
            ] else if (_servers.isEmpty)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 18),
                child: Text(
                  '未发现服务端。请确认服务端已启动并处于同一网段，或返回手动填写地址。',
                  style: theme.textTheme.bodyMedium?.copyWith(
                    color: scheme.onSurfaceVariant,
                    height: 1.5,
                  ),
                ),
              )
            else
              ConstrainedBox(
                constraints: const BoxConstraints(maxHeight: 320),
                child: ListView.separated(
                  shrinkWrap: true,
                  itemCount: _servers.length,
                  separatorBuilder: (_, _) => const Divider(height: 1),
                  itemBuilder: (context, index) {
                    final server = _servers[index];
                    return ListTile(
                      contentPadding: EdgeInsets.zero,
                      leading: CircleAvatar(
                        backgroundColor: scheme.primaryContainer,
                        foregroundColor: scheme.onPrimaryContainer,
                        child: const Icon(Icons.dns_outlined, size: 19),
                      ),
                      title: Text(server.name),
                      subtitle: Text(
                        server.url,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                      trailing: Text(
                        server.serverVersion.isEmpty
                            ? ''
                            : 'v${server.serverVersion}',
                        style: theme.textTheme.labelSmall?.copyWith(
                          color: scheme.onSurfaceVariant,
                        ),
                      ),
                      onTap: () => Navigator.of(context).pop(server.url),
                    );
                  },
                ),
              ),
          ],
        ),
      ),
    );
  }
}
