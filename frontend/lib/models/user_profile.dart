import 'saved_address.dart';

class UserProfile {
  final String id;
  final String email;
  final String username;
  final String? phone;
  final List<String>? frequentAddresses;

  /// Places with coordinates (ADR-0028 §2.8); empty when the account has
  /// none (the server omits the key then).
  final List<SavedAddress> savedAddresses;
  final String role;
  final String? tenantId;
  final String? kycStatus;
  final String? kyeStatus;
  final String? rejectionReason;
  final String? idFrontDoc;
  final String? idBackDoc;
  final String? selfieDoc;
  final String? businessProofDoc;
  final String? accountStatus;
  final String? suspensionReason;
  final bool twoFactorEnabled;

  /// `password`, `google`, `apple`; empty until the profile is loaded.
  final List<String> signInMethods;

  /// The account has no password: sensitive changes are confirmed by signing
  /// in with Google or Apple again.
  bool get isPasswordless =>
      signInMethods.isNotEmpty && !signInMethods.contains('password');

  UserProfile({
    required this.id,
    required this.email,
    required this.username,
    this.phone,
    this.frequentAddresses,
    this.savedAddresses = const [],
    required this.role,
    this.tenantId,
    this.kycStatus,
    this.kyeStatus,
    this.rejectionReason,
    this.idFrontDoc,
    this.idBackDoc,
    this.selfieDoc,
    this.businessProofDoc,
    this.accountStatus,
    this.suspensionReason,
    this.twoFactorEnabled = true,
    this.signInMethods = const [],
  });

  factory UserProfile.fromJson(Map<String, dynamic> json) {
    List<String>? addresses;
    if (json['frequent_addresses'] != null &&
        json['frequent_addresses'] is List) {
      addresses = (json['frequent_addresses'] as List)
          .map((e) => e.toString())
          .toList();
    }

    final saved = <SavedAddress>[
      if (json['saved_addresses'] is List)
        for (final e in json['saved_addresses'] as List)
          if (e is Map) SavedAddress.fromJson(Map<String, dynamic>.from(e)),
    ];

    final twoFactorRaw = json['two_factor_enabled'];
    final bool twoFactorEnabled = twoFactorRaw is bool ? twoFactorRaw : true;

    return UserProfile(
      id: json['user_id'] ?? json['id'] ?? '',
      email: json['email'] ?? '',
      username: json['username'] ?? '',
      phone: json['phone'],
      frequentAddresses: addresses,
      savedAddresses: saved,
      role: json['role'] ?? '',
      tenantId: json['tenant_id'],
      kycStatus: json['kyc_status'],
      kyeStatus: json['kye_status'],
      rejectionReason: json['rejection_reason'],
      idFrontDoc: json['id_front_doc'],
      idBackDoc: json['id_back_doc'],
      selfieDoc: json['selfie_doc'],
      businessProofDoc: json['business_proof_doc'],
      accountStatus: json['account_status'] as String?,
      suspensionReason: json['suspension_reason'] as String?,
      twoFactorEnabled: twoFactorEnabled,
      signInMethods: [
        if (json['sign_in_methods'] is List)
          for (final m in json['sign_in_methods'] as List)
            if (m is String) m,
      ],
    );
  }

  UserProfile copyWith({
    String? id,
    String? email,
    String? username,
    String? phone,
    List<String>? frequentAddresses,
    List<SavedAddress>? savedAddresses,
    String? role,
    String? tenantId,
    String? kycStatus,
    String? kyeStatus,
    String? rejectionReason,
    String? idFrontDoc,
    String? idBackDoc,
    String? selfieDoc,
    String? businessProofDoc,
    String? accountStatus,
    String? suspensionReason,
    bool? twoFactorEnabled,
    List<String>? signInMethods,
  }) {
    return UserProfile(
      id: id ?? this.id,
      email: email ?? this.email,
      username: username ?? this.username,
      phone: phone ?? this.phone,
      frequentAddresses: frequentAddresses ?? this.frequentAddresses,
      savedAddresses: savedAddresses ?? this.savedAddresses,
      role: role ?? this.role,
      tenantId: tenantId ?? this.tenantId,
      kycStatus: kycStatus ?? this.kycStatus,
      kyeStatus: kyeStatus ?? this.kyeStatus,
      rejectionReason: rejectionReason ?? this.rejectionReason,
      idFrontDoc: idFrontDoc ?? this.idFrontDoc,
      idBackDoc: idBackDoc ?? this.idBackDoc,
      selfieDoc: selfieDoc ?? this.selfieDoc,
      businessProofDoc: businessProofDoc ?? this.businessProofDoc,
      accountStatus: accountStatus ?? this.accountStatus,
      suspensionReason: suspensionReason ?? this.suspensionReason,
      twoFactorEnabled: twoFactorEnabled ?? this.twoFactorEnabled,
      signInMethods: signInMethods ?? this.signInMethods,
    );
  }

  String get effectiveKycStatus {
    if (role == 'employee') {
      return kyeStatus ?? '';
    }
    return kycStatus ?? '';
  }

  bool get isApproved => effectiveKycStatus == 'approved';
  bool get isPendingApproval =>
      effectiveKycStatus == 'pending_super_admin_approval';
  bool get isRejected => effectiveKycStatus == 'rejected';
  bool get isSuspended => accountStatus == 'suspended';
  bool get isActiveAccount => !isSuspended;
}
